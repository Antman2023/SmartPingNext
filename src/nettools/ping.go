package nettools

import (
	"bytes"
	"context"
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/net/icmp"
)

var seqCounter uint32

func nextICMPSequence() int {
	return int(atomic.AddUint32(&seqCounter, 1) & 0xFFFF)
}

// A NAT may create a separate flow for each IPv4 Echo identifier. Start
// at a random key per process and advance the ID only when the sequence
// wraps. Allocate the pair atomically across all users of the IPv4 pool.
type echoCounter uint32

var ipv4EchoKeys = echoCounter(uint32(randomUint16())<<16 | uint32(randomUint16()))

func (counter *echoCounter) next() (id, seq int) {
	key := atomic.AddUint32((*uint32)(counter), 1)
	return int(key >> 16), int(key & 0xffff)
}

func (p *icmpPool) nextEchoKey() (int, int) {
	if p.v6 {
		return randomUint16(), nextICMPSequence()
	}
	return ipv4EchoKeys.next()
}

var (
	ErrPingTimeout     = errors.New("request timeout")
	ErrPingUnreachable = errors.New("destination unreachable")
	ErrPingNotReached  = errors.New("destination not reached")
)

type pkg struct {
	msg    icmp.Message
	netmsg []byte
	id     int
	seq    int
	maxrtt time.Duration
	dest   net.Addr
}

type ICMP struct {
	Addr         net.Addr
	RTT          time.Duration
	MaxRTT       time.Duration
	MinRTT       time.Duration
	AvgRTT       time.Duration
	Final        bool
	Timeout      bool
	writeTimeout bool
	Down         bool
	Error        error
}

func (t *pkg) Send(ttl int) ICMP {
	return poolFor(t.dest).sendICMP(t.id, t.seq, ttl, t.netmsg, t.dest, t.maxrtt)
}

func (t *pkg) SendContext(ctx context.Context, ttl int) ICMP {
	return poolFor(t.dest).sendICMPContext(ctx, t.id, t.seq, ttl, t.netmsg, t.dest, t.maxrtt)
}

func RunPing(IpAddr *net.IPAddr, maxrtt time.Duration, maxttl int, seq int) (float64, error) {
	return RunPingContext(context.Background(), IpAddr, maxrtt, maxttl, seq)
}

func RunPingContext(ctx context.Context, IpAddr *net.IPAddr, maxrtt time.Duration, maxttl int, seq int) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if IpAddr == nil || IpAddr.IP.To16() == nil {
		return 0, errors.New("invalid IP destination")
	}
	if maxrtt <= 0 {
		return 0, errors.New("invalid ping timeout")
	}
	if maxttl < 1 || maxttl > 255 {
		return 0, errors.New("invalid TTL or hop limit")
	}
	sender := poolFor(IpAddr)
	id, uniqueSeq := sender.nextEchoKey()
	msg := icmp.Message{Type: sender.echoType(), Code: 0, Body: &icmp.Echo{ID: id, Seq: uniqueSeq, Data: bytes.Repeat([]byte("Go Smart Ping!"), 4)}}
	netmsg, err := msg.Marshal(nil)
	if err != nil {
		return 0, err
	}
	result := sender.sendICMPContext(ctx, id, uniqueSeq, maxttl, netmsg, IpAddr, maxrtt)
	delay, err := evaluatePingResult(result)
	if logrus.IsLevelEnabled(logrus.DebugLevel) {
		logrus.Debugf("[ping-probe] target=%s probe=%d id=%d seq=%d rtt=%s err=%v", IpAddr, seq, id, uniqueSeq, result.RTT, err)
	}
	return delay, err
}

func evaluatePingResult(result ICMP) (float64, error) {
	if result.writeTimeout {
		return 0, errors.New("ICMP write timeout")
	}
	if result.Timeout {
		return 0, ErrPingTimeout
	}
	if result.Down {
		return 0, ErrPingUnreachable
	}
	if result.Error != nil {
		return 0, result.Error
	}
	if !result.Final {
		return 0, ErrPingNotReached
	}
	return float64(result.RTT.Nanoseconds()) / 1e6, nil
}
