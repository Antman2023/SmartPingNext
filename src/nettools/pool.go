package nettools

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"smartping/src/internal/contextlock"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

const (
	defaultICMPReadBufferBytes = 4 * 1024 * 1024
	ipv4ProtocolICMP           = 1
	ipv6ProtocolICMP           = 58
	icmpReadErrorLimit         = 5
	icmpReadRetryInterval      = 10 * time.Millisecond
)

// icmpResponse 是 readLoop 分发给等待者的响应
type icmpResponse struct {
	addr              net.Addr
	receivedAt        time.Time // Captured before parsing and dispatching the packet.
	quotedDestination net.Addr  // Original destination quoted by an ICMP error.
	final             bool      // EchoReply
	down              bool      // DestinationUnreachable
}

type icmpWaiter struct {
	responses   chan icmpResponse
	destination net.Addr
}

// icmpPool 按地址族共享的 ICMP 连接池
type icmpPool struct {
	// Paths needing both locks acquire sendMu before initMu.
	initMu       contextlock.Mutex
	conn         net.PacketConn
	ipconn       *ipv4.PacketConn
	ip6conn      *ipv6.PacketConn
	v6           bool
	listenPacket func(network, address string) (net.PacketConn, error)

	mu      sync.RWMutex
	waiters map[uint32]icmpWaiter

	sendMu contextlock.Mutex // 保护 SetTTL + WriteTo 原子操作
}

var pool icmpPool
var pool6 = icmpPool{v6: true}

func poolFor(dest net.Addr) *icmpPool {
	if addr, ok := dest.(*net.IPAddr); ok && addr != nil && addr.IP.To4() == nil {
		return &pool6
	}
	return &pool
}

func (p *icmpPool) echoType() icmp.Type {
	if p.v6 {
		return ipv6.ICMPTypeEchoRequest
	}
	return ipv4.ICMPTypeEcho
}

// Probes use a fixed IPv6 header with ICMPv6 as the immediate next header.
// Reject truncated quotes and unrelated packets before reading the echo key.
func (p *icmpPool) quotedEcho(data []byte) (uint32, *net.IPAddr) {
	if p.v6 {
		if len(data) < ipv6.HeaderLen+8 || data[0]>>4 != 6 || data[6] != ipv6ProtocolICMP ||
			data[40] != byte(ipv6.ICMPTypeEchoRequest) || data[41] != 0 {
			return 0, nil
		}
		return binary.BigEndian.Uint32(data[44:48]), &net.IPAddr{IP: append(net.IP(nil), data[24:40]...)}
	}
	key, ok := embeddedEchoWaiterKey(data)
	if !ok {
		return 0, nil
	}
	return key, &net.IPAddr{IP: net.IPv4(data[16], data[17], data[18], data[19])}
}

// waiterKey 生成等待者唯一标识
func waiterKey(id, seq int) uint32 {
	return uint32((id&0xFFFF)<<16 | (seq & 0xFFFF))
}

func embeddedEchoWaiterKey(data []byte) (uint32, bool) {
	if len(data) < ipv4.HeaderLen || data[0]>>4 != 4 {
		return 0, false
	}
	headerLength := int(data[0]&0x0f) * 4
	if headerLength < ipv4.HeaderLen || len(data) < headerLength+8 || data[9] != ipv4ProtocolICMP {
		return 0, false
	}
	if data[headerLength] != byte(ipv4.ICMPTypeEcho) || data[headerLength+1] != 0 {
		return 0, false
	}
	id := int(binary.BigEndian.Uint16(data[headerLength+4 : headerLength+6]))
	seq := int(binary.BigEndian.Uint16(data[headerLength+6 : headerLength+8]))
	return waiterKey(id, seq), true
}

// init 惰性初始化全局 socket
func (p *icmpPool) init() error {
	p.initMu.Lock()
	defer p.initMu.Unlock()
	return p.initLocked()
}

// initLocked requires initMu to be held by the caller.
func (p *icmpPool) initLocked() error {
	if p.conn != nil {
		return nil
	}

	listenPacket := p.listenPacket
	if listenPacket == nil {
		listenPacket = net.ListenPacket
	}
	network, bind := "ip4:icmp", "0.0.0.0"
	if p.v6 {
		network, bind = "ip6:58", "::"
	}
	conn, err := listenPacket(network, bind)
	if err != nil {
		return err
	}
	if p.waiters == nil {
		p.waiters = make(map[uint32]icmpWaiter)
	}
	if connWithReadBuffer, ok := conn.(interface{ SetReadBuffer(bytes int) error }); ok {
		if err := connWithReadBuffer.SetReadBuffer(defaultICMPReadBufferBytes); err != nil {
			logrus.Warnf("[icmpPool:init] SetReadBuffer(%d) failed: %v", defaultICMPReadBufferBytes, err)
		}
	}
	p.conn = conn
	if p.v6 {
		p.ip6conn = ipv6.NewPacketConn(conn)
	} else {
		p.ipconn = ipv4.NewPacketConn(conn)
	}
	go p.readLoop(conn)
	return nil
}

// register 注册一个等待者，返回接收 channel
func (p *icmpPool) register(key uint32, destination net.Addr) (chan icmpResponse, bool) {
	ch := make(chan icmpResponse, 1)
	p.mu.Lock()
	if _, exists := p.waiters[key]; exists {
		p.mu.Unlock()
		return nil, false
	}
	p.waiters[key] = icmpWaiter{responses: ch, destination: destination}
	p.mu.Unlock()
	return ch, true
}

// unregister 移除等待者
func (p *icmpPool) unregister(key uint32, responses chan icmpResponse) {
	p.mu.Lock()
	// A closed pool may already have a new request using the same identifier.
	if waiter, exists := p.waiters[key]; exists && waiter.responses == responses {
		delete(p.waiters, key)
	}
	p.mu.Unlock()
}

func (p *icmpPool) dispatchFrom(conn net.PacketConn, key uint32, resp icmpResponse) {
	p.initMu.Lock()
	defer p.initMu.Unlock()
	if p.conn == conn {
		p.dispatch(key, resp)
	}
}

// dispatch 将响应分发给对应等待者
func (p *icmpPool) dispatch(key uint32, resp icmpResponse) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	waiter, ok := p.waiters[key]
	if ok {
		if resp.quotedDestination != nil && !sameIPAddress(resp.quotedDestination, waiter.destination) {
			return
		}
		if resp.final && !sameIPAddress(resp.addr, waiter.destination) {
			return
		}
		select {
		case waiter.responses <- resp:
		default:
		}
	}
}

// readLoop 持续读取所有 ICMP 报文并按 (ID, Seq) 分发
func (p *icmpPool) readLoop(conn net.PacketConn) {
	protocol := ipv4ProtocolICMP
	if p.v6 {
		protocol = ipv6ProtocolICMP
	}
	buf := make([]byte, 1500)
	consecutiveErrors := 0
	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				p.retireConnection(conn)
				return
			}
			p.initMu.Lock()
			current := p.conn == conn
			p.initMu.Unlock()
			if !current {
				return
			}
			consecutiveErrors++
			if consecutiveErrors >= icmpReadErrorLimit {
				logrus.Warnf("[icmpPool:readLoop] retiring connection after %d consecutive read errors: %v", consecutiveErrors, err)
				p.retireConnection(conn)
				return
			}
			// Allow short error bursts to recover, but do not spin forever on a
			// broken socket. The next probe lazily opens a replacement if needed.
			logrus.Debug("[icmpPool:readLoop] ReadFrom error: ", err)
			time.Sleep(icmpReadRetryInterval << (consecutiveErrors - 1))
			continue
		}

		receivedAt := time.Now()
		// A successful socket read breaks the error streak, even if the ICMP
		// payload is malformed or does not match one of our current requests.
		consecutiveErrors = 0
		// Go 的 IPConn.ReadFrom 已通过 stripIPv4Header 剥离 IP 头，
		// 此处 buf[:n] 即为纯 ICMP 载荷。
		msg, err := icmp.ParseMessage(protocol, buf[:n])
		if err != nil {
			continue
		}

		switch msg.Type {
		case ipv4.ICMPTypeEchoReply, ipv6.ICMPTypeEchoReply:
			echo, ok := msg.Body.(*icmp.Echo)
			if !ok || msg.Code != 0 {
				continue
			}
			key := waiterKey(echo.ID, echo.Seq)
			p.dispatchFrom(conn, key, icmpResponse{addr: addr, receivedAt: receivedAt, final: true})

		case ipv4.ICMPTypeTimeExceeded, ipv6.ICMPTypeTimeExceeded,
			ipv4.ICMPTypeDestinationUnreachable, ipv6.ICMPTypeDestinationUnreachable:
			var data []byte
			down := false
			switch body := msg.Body.(type) {
			case *icmp.TimeExceeded:
				data = body.Data
			case *icmp.DstUnreach:
				data, down = body.Data, true
			default:
				continue
			}
			key, destination := p.quotedEcho(data)
			if destination != nil {
				p.dispatchFrom(conn, key, icmpResponse{addr: addr, receivedAt: receivedAt, down: down, quotedDestination: destination})
			}
		}
	}
}

func CloseICMPPool() error {
	return errors.Join(pool.close(), pool6.close())
}

func (p *icmpPool) close() error {
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	p.initMu.Lock()
	defer p.initMu.Unlock()
	return p.closeLocked()
}

// A reader may exit after a replacement socket has already been opened.
// Only reset the lifecycle that belongs to this reader.
func (p *icmpPool) retireConnection(conn net.PacketConn) {
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	p.initMu.Lock()
	defer p.initMu.Unlock()
	if p.conn == conn {
		_ = p.closeLocked()
	}
}

// closeLocked requires sendMu followed by initMu, matching the send path.
func (p *icmpPool) closeLocked() error {
	var err error
	if p.conn != nil {
		err = p.conn.Close()
		p.conn = nil
		p.ipconn = nil
		p.ip6conn = nil
	}
	p.mu.Lock()
	for key, waiter := range p.waiters {
		close(waiter.responses)
		delete(p.waiters, key)
	}
	p.mu.Unlock()
	return err
}

// sendICMP 发送 ICMP 报文并等待响应
func (p *icmpPool) sendICMP(id, seq, ttl int, msg []byte, dest net.Addr, timeout time.Duration) ICMP {
	return p.sendICMPContext(context.Background(), id, seq, ttl, msg, dest, timeout)
}

func (p *icmpPool) sendICMPContext(ctx context.Context, id, seq, ttl int, msg []byte, dest net.Addr, timeout time.Duration) ICMP {
	if err := ctx.Err(); err != nil {
		return ICMP{Error: err}
	}
	// Wait for write access before taking the lifecycle lock: a queued sender
	// must not block response dispatch from the current connection.
	if err := p.sendMu.LockContext(ctx); err != nil {
		return ICMP{Error: err}
	}
	if err := p.initMu.LockContext(ctx); err != nil {
		p.sendMu.Unlock()
		return ICMP{Error: err}
	}
	// Keep initialization and registration in the same lifecycle as the send.
	if err := p.initLocked(); err != nil {
		p.initMu.Unlock()
		p.sendMu.Unlock()
		return ICMP{Error: err}
	}

	key := waiterKey(id, seq)
	ch, registered := p.register(key, dest)
	if !registered {
		p.initMu.Unlock()
		p.sendMu.Unlock()
		return ICMP{Error: errors.New("icmp request identifier collision")}
	}
	defer p.unregister(key, ch)

	p.initMu.Unlock()
	if p.conn == nil || (p.v6 && p.ip6conn == nil) || (!p.v6 && p.ipconn == nil) {
		p.sendMu.Unlock()
		return ICMP{Error: net.ErrClosed}
	}
	if err := ctx.Err(); err != nil {
		p.sendMu.Unlock()
		return ICMP{Error: err}
	}
	var err error
	if p.v6 {
		err = p.ip6conn.SetHopLimit(ttl)
	} else {
		err = p.ipconn.SetTTL(ttl)
	}
	if err != nil {
		p.sendMu.Unlock()
		return ICMP{Error: err}
	}
	sendOn := time.Now()
	err = writeICMPPacketContext(ctx, p.conn, msg, dest, sendOn.Add(timeout))
	p.sendMu.Unlock()
	if err != nil {
		var networkError net.Error
		if ctx.Err() == nil && errors.As(err, &networkError) && networkError.Timeout() {
			return ICMP{Timeout: true, writeTimeout: true}
		}
		return ICMP{Error: err}
	}

	return waitForICMPResponse(ctx, ch, sendOn, timeout, dest)
}

type icmpPacketWriter interface {
	SetWriteDeadline(time.Time) error
	WriteTo([]byte, net.Addr) (int, error)
}

// The caller must hold sendMu until this returns: deadlines belong to the
// shared socket, and a cancellation callback must not outlive its own write.
func writeICMPPacketContext(ctx context.Context, conn icmpPacketWriter, message []byte, destination net.Addr, deadline time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	callbackDone := make(chan struct{})
	stopCancellation := context.AfterFunc(ctx, func() {
		defer close(callbackDone)
		_ = conn.SetWriteDeadline(time.Now())
	})
	written, err := conn.WriteTo(message, destination)
	if !stopCancellation() {
		<-callbackDone
	}
	if contextError := ctx.Err(); contextError != nil {
		return contextError
	}
	if err == nil && written != len(message) {
		return io.ErrShortWrite
	}
	return err
}

func waitForICMPResponse(ctx context.Context, ch <-chan icmpResponse, sendOn time.Time, timeout time.Duration, destination net.Addr) ICMP {
	timer := time.NewTimer(time.Until(sendOn.Add(timeout)))
	defer timer.Stop()
	expired := false
	for {
		if err := ctx.Err(); err != nil {
			return ICMP{Error: err}
		}
		var resp icmpResponse
		var ok bool
		// A response received within the deadline remains valid even when its
		// consumer resumes after the timer fires. Drain queued responses first.
		select {
		case resp, ok = <-ch:
		default:
			if expired {
				return ICMP{Timeout: true}
			}
			select {
			case resp, ok = <-ch:
			case <-timer.C:
				expired = true
				continue
			case <-ctx.Done():
				return ICMP{Error: ctx.Err()}
			}
		}
		if err := ctx.Err(); err != nil {
			return ICMP{Error: err}
		}
		if !ok {
			return ICMP{Error: net.ErrClosed}
		}
		if resp.final && !sameIPAddress(resp.addr, destination) {
			continue
		}
		rtt := resp.receivedAt.Sub(sendOn)
		if rtt < 0 {
			continue
		}
		if rtt > timeout {
			return ICMP{Timeout: true}
		}
		return ICMP{
			Addr:  resp.addr,
			RTT:   rtt,
			Final: resp.final,
			Down:  resp.down,
		}
	}
}

func sameIPAddress(left, right net.Addr) bool {
	leftIP, leftOK := left.(*net.IPAddr)
	rightIP, rightOK := right.(*net.IPAddr)
	return leftOK && rightOK && leftIP != nil && rightIP != nil && leftIP.IP.Equal(rightIP.IP)
}
