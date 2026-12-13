package nettools

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv6"
)

func TestResolveDualStack(t *testing.T) {
	v4, v6 := net.ParseIP("192.0.2.1"), net.ParseIP("2001:db8::1")
	for _, tc := range []struct {
		host    string
		answers []net.IP
		want    net.IP
	}{
		{"2001:DB8::1", nil, v6},
		{"ipv6.example", []net.IP{v6}, v6},
		{"dual.example", []net.IP{v6, v4}, v4},
	} {
		addr, err := resolveIPContext(context.Background(), tc.host, "ip", func(ctx context.Context, network, host string) ([]net.IP, error) {
			if tc.answers == nil || network != "ip" || host != tc.host {
				t.Fatalf("unexpected lookup %s %s", network, host)
			}
			return tc.answers, nil
		})
		if err != nil || !addr.IP.Equal(tc.want) {
			t.Fatalf("%s got %v, %v", tc.host, addr, err)
		}
	}
}

func TestIPv6ProbeResponses(t *testing.T) {
	dest := &net.IPAddr{IP: net.ParseIP("2001:db8::1")}
	router := &net.IPAddr{IP: net.ParseIP("2001:db8::2")}
	if poolFor(dest) == poolFor(&net.IPAddr{IP: net.IPv4zero}) || poolFor(dest).echoType() != ipv6.ICMPTypeEchoRequest {
		t.Fatal("incorrect ICMP family")
	}
	reader := &scriptedICMPReader{steps: make(chan icmpReadStep, 8), closed: make(chan struct{})}
	p := &icmpPool{v6: true, conn: reader, waiters: make(map[uint32]icmpWaiter)}
	startScriptedICMPReader(t, p, reader)
	key := waiterKey(12, 34)
	ch, _ := p.register(key, dest)
	quote := make([]byte, 48)
	quote[0], quote[6], quote[40] = 0x60, 58, 128
	copy(quote[24:40], dest.IP)
	binary.BigEndian.PutUint32(quote[44:], key)
	for _, index := range []int{0, 6, 40, 41} {
		invalid := append([]byte(nil), quote...)
		invalid[index] ^= 0x10
		if _, addr := p.quotedEcho(invalid); addr != nil {
			t.Fatalf("accepted malformed field at %d", index)
		}
	}
	if _, addr := p.quotedEcho(quote[:47]); addr != nil {
		t.Fatal("accepted truncated echo")
	}
	send := func(from net.Addr, typ icmp.Type, body icmp.MessageBody) {
		packet, err := (&icmp.Message{Type: typ, Body: body}).Marshal(nil)
		if err != nil {
			t.Fatal(err)
		}
		reader.steps <- icmpReadStep{packet: packet, addr: from}
	}
	check := func(final, down bool, from net.Addr) {
		t.Helper()
		select {
		case result := <-ch:
			if result.final != final || result.down != down || !sameIPAddress(result.addr, from) {
				t.Fatalf("unexpected response %+v", result)
			}
		case <-time.After(time.Second):
			t.Fatal("missing ICMPv6 response")
		}
	}
	wrong := append([]byte(nil), quote...)
	copy(wrong[24:40], router.IP)
	send(router, ipv6.ICMPTypeDestinationUnreachable, &icmp.DstUnreach{Data: wrong})
	send(router, ipv6.ICMPTypeEchoReply, &icmp.Echo{ID: 12, Seq: 34})
	send(router, ipv6.ICMPTypeTimeExceeded, &icmp.TimeExceeded{Data: quote})
	check(false, false, router)
	send(router, ipv6.ICMPTypeDestinationUnreachable, &icmp.DstUnreach{Data: quote})
	check(false, true, router)
	send(dest, ipv6.ICMPTypeEchoReply, &icmp.Echo{ID: 12, Seq: 34})
	check(true, false, dest)
}

// Exercise the IPv6 socket options and write path without requiring CAP_NET_RAW.
func TestIPv6PoolLoopbackHopLimit(t *testing.T) {
	receiver, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	defer receiver.Close()
	p := &icmpPool{v6: true, listenPacket: func(network, addr string) (net.PacketConn, error) {
		if network != "ip6:58" || addr != "::" {
			t.Errorf("unexpected socket %s %s", network, addr)
		}
		return net.ListenPacket("udp6", "[::1]:0")
	}}
	defer p.close()
	msg, err := (&icmp.Message{Type: p.echoType(), Body: &icmp.Echo{ID: 12, Seq: 34}}).Marshal(nil)
	if err != nil {
		t.Fatal(err)
	}
	result := p.sendICMP(12, 34, 17, msg, receiver.LocalAddr(), 50*time.Millisecond)
	if !result.Timeout || result.Error != nil {
		t.Fatalf("expected unanswered probe, got %+v", result)
	}
	if limit, err := p.ip6conn.HopLimit(); err != nil || limit != 17 {
		t.Fatalf("hop limit %d, %v", limit, err)
	}
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 64)
	n, _, err := receiver.ReadFrom(buf)
	if err != nil || n != 8 || buf[0] != 128 || binary.BigEndian.Uint32(buf[4:8]) != waiterKey(12, 34) {
		t.Fatalf("unexpected echo %x, %v", buf[:n], err)
	}
}
