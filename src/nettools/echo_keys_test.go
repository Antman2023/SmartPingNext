package nettools

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func TestIPv4EchoIdentifierChangesOnlyAtSequenceWrap(t *testing.T) {
	counter := echoCounter(0xaffe0000)
	for i := 1; i <= 65536; i++ {
		id, seq := counter.next()
		if id != 0xaffe+i/65536 || seq != i%65536 {
			t.Fatalf("probe %d got %d/%d", i, id, seq)
		}
	}
	counter = 0xffffffff
	if id, seq := counter.next(); id != 0 || seq != 0 {
		t.Fatalf("wrap = %d/%d", id, seq)
	}
}

func TestConcurrentIPv4EchoKeysAcrossWrap(t *testing.T) {
	const workers, perWorker = 32, 4096
	keys := make(chan uint32, workers*perWorker)
	counter := echoCounter(0xfffffff0)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				keys <- waiterKey(counter.next())
			}
		}()
	}
	wg.Wait()
	close(keys)
	seen := make(map[uint32]bool)
	for k := range keys {
		if seen[k] {
			t.Fatalf("duplicate key %08x", k)
		}
		seen[k] = true
	}
	if len(seen) != workers*perWorker {
		t.Fatalf("allocated %d keys", len(seen))
	}
}

// Simulate a map burst interleaved with monitoring of the same destinations.
// Use the production packet parser, router and deadline handling without raw sockets.
func TestMixedEchoBurstIsolation(t *testing.T) {
	for _, v6 := range []bool{false, true} {
		base := net.ParseIP("192.0.2.1")
		wrong := &net.IPAddr{IP: net.ParseIP("192.0.2.254")}
		var reply icmp.Type = ipv4.ICMPTypeEchoReply
		if v6 {
			base = net.ParseIP("2001:db8::1")
			wrong.IP = net.ParseIP("2001:db8::fe")
			reply = ipv6.ICMPTypeEchoReply
		}
		const probes = 240*3 + 20
		reader := &scriptedICMPReader{steps: make(chan icmpReadStep, probes*2), closed: make(chan struct{})}
		p := &icmpPool{v6: v6, conn: reader, waiters: make(map[uint32]icmpWaiter)}
		startScriptedICMPReader(t, p, reader)
		destinations := make([]*net.IPAddr, probes)
		keys := make([]uint32, probes)
		channels := make([]chan icmpResponse, probes)
		start := time.Now()
		for i := range keys {
			ip := append(net.IP(nil), base...)
			ip[len(ip)-1] = byte(1 + i%240)
			destinations[i] = &net.IPAddr{IP: ip}
			keys[i] = waiterKey(p.nextEchoKey())
			ch, ok := p.register(keys[i], destinations[i])
			if !ok {
				t.Fatalf("duplicate request %d", i)
			}
			channels[i] = ch
		}
		for i := len(keys) - 1; i >= 0; i-- {
			key := keys[i]
			msg := icmp.Message{Type: reply, Body: &icmp.Echo{ID: int(key >> 16), Seq: int(key & 0xffff)}}
			packet, err := msg.Marshal(nil)
			if err != nil {
				t.Fatal(err)
			}
			reader.steps <- icmpReadStep{packet: packet, addr: wrong}
			reader.steps <- icmpReadStep{packet: packet, addr: destinations[i]}
		}
		for i, ch := range channels {
			res := waitForICMPResponse(context.Background(), ch, start, 3*time.Second, destinations[i])
			if !res.Final || !sameIPAddress(res.Addr, destinations[i]) {
				t.Fatalf("v6=%v request %d: %+v", v6, i, res)
			}
			p.unregister(keys[i], ch)
		}
	}
}

func TestPingFailureCategories(t *testing.T) {
	for _, tc := range []struct {
		result ICMP
		want   error
	}{
		{ICMP{Timeout: true}, ErrPingTimeout},
		{ICMP{Down: true}, ErrPingUnreachable},
		{ICMP{}, ErrPingNotReached},
		{ICMP{Error: net.ErrClosed}, net.ErrClosed},
	} {
		if _, err := evaluatePingResult(tc.result); !errors.Is(err, tc.want) {
			t.Fatalf("got %v, want %v", err, tc.want)
		}
	}
	if _, err := evaluatePingResult(ICMP{Timeout: true, writeTimeout: true}); err == nil || errors.Is(err, ErrPingTimeout) {
		t.Fatalf("write timeout classified as reply loss: %v", err)
	}
}

// Inspect the marshalled messages at WriteTo and reflect them into the
// real read loop. Only the TTL socket option uses a loopback UDP socket.
type echoReflector struct {
	*scriptedICMPReader
	keys []uint32
}

func (c *echoReflector) WriteTo(packet []byte, dest net.Addr) (int, error) {
	msg, err := icmp.ParseMessage(ipv4ProtocolICMP, packet)
	if err != nil {
		return 0, err
	}
	echo, ok := msg.Body.(*icmp.Echo)
	if !ok || msg.Type != ipv4.ICMPTypeEcho {
		return 0, errors.New("expected IPv4 echo request")
	}
	c.keys = append(c.keys, waiterKey(echo.ID, echo.Seq))
	msg.Type = ipv4.ICMPTypeEchoReply
	reply, err := msg.Marshal(nil)
	if err != nil {
		return 0, err
	}
	c.steps <- icmpReadStep{packet: reply, addr: dest}
	return len(packet), nil
}

func TestIPv4PingAndMTRShareWireKeys(t *testing.T) {
	ttl, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ttl.Close()
	if err := pool.close(); err != nil {
		t.Fatal(err)
	}
	conn := &echoReflector{scriptedICMPReader: &scriptedICMPReader{steps: make(chan icmpReadStep, 1), closed: make(chan struct{})}}
	pool.initMu.Lock()
	pool.conn = conn
	pool.ipconn = ipv4.NewPacketConn(ttl)
	pool.waiters = make(map[uint32]icmpWaiter)
	pool.initMu.Unlock()
	done := make(chan struct{})
	go func() { defer close(done); pool.readLoop(conn) }()
	defer func() { pool.close(); <-done }()
	dest := &net.IPAddr{IP: net.ParseIP("192.0.2.7")}
	for i := 0; i < 20; i++ {
		if _, err := RunPingContext(context.Background(), dest, time.Second, 64, 0); err != nil {
			t.Fatal(err)
		}
		if !sendMtrProbeContext(context.Background(), dest, time.Second, 8).Final {
			t.Fatal("MTR did not match echo")
		}
	}
	if len(conn.keys) != 40 {
		t.Fatalf("got %d packets", len(conn.keys))
	}
	for i, k := range conn.keys {
		if k != conn.keys[0]+uint32(i) {
			t.Fatalf("unexpected wire key %08x at %d", k, i)
		}
	}
}
