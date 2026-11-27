package repository

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type registrationNativeCommitProxyMode20261108 uint8

const (
	registrationNativeCommitBeforeForward20261108 registrationNativeCommitProxyMode20261108 = iota + 1
	registrationNativeCommitAfterServerOK20261108

	registrationNativeCommitMaxPayload20261108                = 1 << 20
	registrationNativeCommitSocketTimeout20261108             = 30 * time.Second
	registrationNativeCommitLifetime20261108                  = 2 * time.Minute
	registrationNativeCommitClientCompress20261108     uint32 = 1 << 5
	registrationNativeCommitClientSSL20261108          uint32 = 1 << 11
	registrationNativeCommitClientProtocol4120261108   uint32 = 1 << 9
	registrationNativeCommitClientSessionTrack20261108 uint32 = 1 << 23
	registrationNativeCommitClientZSTD20261108         uint32 = 1 << 26
)

type registrationNativeCommitProxyEvent20261108 struct {
	Sequence uint64
	Name     string
}

type registrationNativeCommitProxyLedger20261108 struct {
	Mode                   registrationNativeCommitProxyMode20261108
	Observed               bool
	Forwarded              bool
	ServerOK               bool
	Dropped                bool
	CommitDropped          bool
	ReplyDropped           bool
	ClientClosed           bool
	ServerClosed           bool
	Completed              bool
	OwnedWorkersJoined     bool
	OwnedGoroutinesStopped bool
	CommitPacketLength     int
	ReplyPacketLength      int
	CommitPacketSHA256     string
	ReplyPacketSHA256      string
	CommitPacketWire       []byte
	ReplyPacketWire        []byte
	Error                  string
	Events                 []registrationNativeCommitProxyEvent20261108
}

type registrationNativeCommitPacket20261108 struct {
	wire []byte
	seq  byte
}

type registrationNativeCommitPending20261108 struct {
	forwardDone chan struct{}
	forwarded   bool
}

type registrationNativeCommitProxy20261108 struct {
	ctx      context.Context
	cancel   context.CancelFunc
	listener net.Listener
	address  string
	mode     registrationNativeCommitProxyMode20261108
	done     chan struct{}
	closed   chan struct{}
	runWG    sync.WaitGroup
	stopOnce sync.Once

	mu                sync.Mutex
	closing           bool
	client            net.Conn
	server            net.Conn
	handshakeComplete bool
	clientFlags       uint32
	pending           *registrationNativeCommitPending20261108
	ledger            registrationNativeCommitProxyLedger20261108
}

// This is a single, serialized native MySQL connection, not a SQL Server oracle.
// Callers must explicitly use tls=false, disable compression, and not pipeline.
func startRegistrationNativeCommitProxy20261108(ctx context.Context, upstream string, mode registrationNativeCommitProxyMode20261108, tlsDisabled bool) (*registrationNativeCommitProxy20261108, error) {
	if ctx == nil {
		return nil, errors.New("commit proxy requires a context")
	}
	if upstream != "127.0.0.1:13306" {
		return nil, errors.New("commit proxy upstream must be exactly 127.0.0.1:13306")
	}
	if !tlsDisabled {
		return nil, errors.New("commit proxy requires explicitly disabled TLS")
	}
	if mode != registrationNativeCommitBeforeForward20261108 && mode != registrationNativeCommitAfterServerOK20261108 {
		return nil, errors.New("unsupported commit proxy mode")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	proxyCtx, cancel := context.WithTimeout(ctx, registrationNativeCommitLifetime20261108)
	p := &registrationNativeCommitProxy20261108{
		ctx:      proxyCtx,
		cancel:   cancel,
		listener: listener,
		address:  listener.Addr().String(),
		mode:     mode,
		done:     make(chan struct{}),
		closed:   make(chan struct{}),
		ledger:   registrationNativeCommitProxyLedger20261108{Mode: mode},
	}
	p.runWG.Add(1)
	go func() {
		defer p.runWG.Done()
		p.run(upstream)
	}()
	return p, nil
}

func (p *registrationNativeCommitProxy20261108) Address() string {
	return p.address
}

// Done joins pumps and the watcher; Close additionally joins the coordinator.
func (p *registrationNativeCommitProxy20261108) Done() <-chan struct{} {
	return p.done
}

func (p *registrationNativeCommitProxy20261108) Ledger() registrationNativeCommitProxyLedger20261108 {
	p.mu.Lock()
	defer p.mu.Unlock()
	ledger := p.ledger
	ledger.Events = append([]registrationNativeCommitProxyEvent20261108(nil), ledger.Events...)
	ledger.CommitPacketWire = append([]byte(nil), ledger.CommitPacketWire...)
	ledger.ReplyPacketWire = append([]byte(nil), ledger.ReplyPacketWire...)
	return ledger
}

func (p *registrationNativeCommitProxy20261108) Close() error {
	p.shutdown()
	p.cancel()
	p.runWG.Wait()
	<-p.done
	p.mu.Lock()
	if !p.ledger.OwnedGoroutinesStopped {
		p.ledger.OwnedGoroutinesStopped = true
		p.eventLocked("all owned goroutines stopped")
	}
	p.mu.Unlock()
	ledger := p.Ledger()
	if ledger.Error != "" {
		return errors.New(ledger.Error)
	}
	return nil
}

func (p *registrationNativeCommitProxy20261108) eventLocked(name string) {
	p.ledger.Events = append(p.ledger.Events, registrationNativeCommitProxyEvent20261108{
		Sequence: uint64(len(p.ledger.Events) + 1),
		Name:     name,
	})
}

// Errors contain only stage names and transport errors, never auth packets.
func (p *registrationNativeCommitProxy20261108) recordError(stage string, err error) {
	if err == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closing {
		return
	}
	if p.ledger.Error == "" {
		p.ledger.Error = stage + ": " + err.Error()
	}
	p.eventLocked(stage + " failed")
}

func (p *registrationNativeCommitProxy20261108) closeSocket(conn net.Conn, client bool) {
	if conn == nil {
		return
	}
	err := conn.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	name := "server"
	if client {
		name = "client"
	}
	if err != nil && !errors.Is(err, net.ErrClosed) {
		if p.ledger.Error == "" {
			p.ledger.Error = name + " close: " + err.Error()
		}
		p.eventLocked(name + " close failed")
		return
	}
	if client {
		p.ledger.ClientClosed = true
	} else {
		p.ledger.ServerClosed = true
	}
	p.eventLocked(name + " socket closed")
}

func (p *registrationNativeCommitProxy20261108) registerSocket(conn net.Conn, client bool) bool {
	p.mu.Lock()
	if p.closing {
		p.mu.Unlock()
		p.closeSocket(conn, client)
		return false
	}
	if client {
		p.client = conn
		p.eventLocked("client accepted")
	} else {
		p.server = conn
		p.eventLocked("upstream connected")
	}
	p.mu.Unlock()
	return true
}

func (p *registrationNativeCommitProxy20261108) shutdown() {
	p.stopOnce.Do(func() {
		p.mu.Lock()
		p.closing = true
		client, server := p.client, p.server
		close(p.closed)
		p.eventLocked("shutdown started")
		p.mu.Unlock()
		_ = p.listener.Close()
		p.closeSocket(client, true)
		p.closeSocket(server, false)
	})
}

func (p *registrationNativeCommitProxy20261108) run(upstream string) {
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-p.ctx.Done():
			p.recordError("context", p.ctx.Err())
			p.shutdown()
		case <-p.closed:
		}
	}()
	defer func() {
		p.shutdown()
		p.cancel()
		<-watcherDone
		p.mu.Lock()
		p.ledger.Completed = true
		p.ledger.OwnedWorkersJoined = true
		p.eventLocked("owned workers joined")
		p.mu.Unlock()
		close(p.done)
	}()

	client, err := p.listener.Accept()
	if err != nil {
		p.recordError("accept", err)
		return
	}
	if !p.registerSocket(client, true) {
		return
	}
	// No second connection can be accepted, including a driver's reconnect.
	_ = p.listener.Close()
	dialer := net.Dialer{Timeout: 5 * time.Second}
	server, err := dialer.DialContext(p.ctx, "tcp4", upstream)
	if err != nil {
		p.recordError("upstream dial", err)
		return
	}
	if !p.registerSocket(server, false) {
		return
	}

	var pumps sync.WaitGroup
	pumps.Add(2)
	go func() {
		defer pumps.Done()
		p.recordError("client pump", p.pumpClient(client, server))
		p.shutdown()
	}()
	go func() {
		defer pumps.Done()
		p.recordError("server pump", p.pumpServer(server, client))
		p.shutdown()
	}()
	pumps.Wait()
}

func registrationNativeCommitReadPacket20261108(conn net.Conn) (registrationNativeCommitPacket20261108, error) {
	if err := conn.SetReadDeadline(time.Now().Add(registrationNativeCommitSocketTimeout20261108)); err != nil {
		return registrationNativeCommitPacket20261108{}, err
	}
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return registrationNativeCommitPacket20261108{}, err
	}
	length := int(header[0]) | int(header[1])<<8 | int(header[2])<<16
	if length > registrationNativeCommitMaxPayload20261108 {
		return registrationNativeCommitPacket20261108{}, errors.New("packet exceeds bounded payload limit; continuation packets unsupported")
	}
	wire := make([]byte, 4+length)
	copy(wire, header[:])
	if _, err := io.ReadFull(conn, wire[4:]); err != nil {
		return registrationNativeCommitPacket20261108{}, err
	}
	return registrationNativeCommitPacket20261108{wire: wire, seq: header[3]}, nil
}

func registrationNativeCommitWritePacket20261108(conn net.Conn, packet registrationNativeCommitPacket20261108) error {
	if err := conn.SetWriteDeadline(time.Now().Add(registrationNativeCommitSocketTimeout20261108)); err != nil {
		return err
	}
	remaining := packet.wire
	for len(remaining) != 0 {
		n, err := conn.Write(remaining)
		if err != nil {
			return err
		}
		if n <= 0 || n > len(remaining) {
			return io.ErrShortWrite
		}
		remaining = remaining[n:]
	}
	return nil
}

func registrationNativeCommitPacketHash20261108(packet registrationNativeCommitPacket20261108) string {
	sum := sha256.Sum256(packet.wire)
	return hex.EncodeToString(sum[:])
}

func registrationNativeCommitIsExact20261108(packet registrationNativeCommitPacket20261108) bool {
	return packet.seq == 0 && len(packet.wire) == 11 && string(packet.wire[4:]) == "\x03COMMIT"
}

func (p *registrationNativeCommitProxy20261108) pumpClient(client, server net.Conn) error {
	first := true
	for {
		packet, err := registrationNativeCommitReadPacket20261108(client)
		if err != nil {
			return err
		}
		if first {
			first = false
			payload := packet.wire[4:]
			if packet.seq != 1 || len(payload) < 32 {
				return errors.New("expected protocol41 plaintext handshake response")
			}
			flags := binary.LittleEndian.Uint32(payload[:4])
			if flags&registrationNativeCommitClientSSL20261108 != 0 {
				return errors.New("TLS handshake is unsupported; DSN must use tls=false")
			}
			if flags&(registrationNativeCommitClientCompress20261108|registrationNativeCommitClientZSTD20261108) != 0 {
				return errors.New("compressed protocol is unsupported")
			}
			if flags&registrationNativeCommitClientProtocol4120261108 == 0 {
				return errors.New("protocol41 capability is required")
			}
			p.mu.Lock()
			p.clientFlags = flags
			p.mu.Unlock()
		}

		p.mu.Lock()
		eligible := p.handshakeComplete && registrationNativeCommitIsExact20261108(packet)
		if eligible {
			p.ledger.Observed = true
			p.ledger.CommitPacketLength = len(packet.wire)
			p.ledger.CommitPacketSHA256 = registrationNativeCommitPacketHash20261108(packet)
			p.ledger.CommitPacketWire = append([]byte(nil), packet.wire...)
			p.eventLocked("exact COMMIT observed")
			if p.mode == registrationNativeCommitBeforeForward20261108 {
				p.ledger.Dropped = true
				p.ledger.CommitDropped = true
				p.eventLocked("COMMIT withheld before forwarding")
				p.mu.Unlock()
				p.shutdown()
				return nil
			}
			pending := &registrationNativeCommitPending20261108{forwardDone: make(chan struct{})}
			p.pending = pending
			p.mu.Unlock()
			err := registrationNativeCommitWritePacket20261108(server, packet)
			p.mu.Lock()
			pending.forwarded = err == nil
			if pending.forwarded {
				p.ledger.Forwarded = true
				p.eventLocked("complete COMMIT forwarded")
			}
			close(pending.forwardDone)
			p.mu.Unlock()
			if err != nil {
				return err
			}
			// The response pump owns the next step; no reconnect or next command.
			<-p.closed
			return nil
		}
		p.mu.Unlock()
		if err := registrationNativeCommitWritePacket20261108(server, packet); err != nil {
			return err
		}
	}
}

func (p *registrationNativeCommitProxy20261108) pumpServer(server, client net.Conn) error {
	greeting := true
	for {
		packet, err := registrationNativeCommitReadPacket20261108(server)
		if err != nil {
			return err
		}
		payload := packet.wire[4:]
		p.mu.Lock()
		handshakeComplete := p.handshakeComplete
		flags := p.clientFlags
		pending := p.pending
		p.mu.Unlock()
		if !handshakeComplete {
			if greeting {
				greeting = false
				if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
					return err
				}
				if packet.seq != 0 || len(payload) == 0 || payload[0] != 0x0a {
					return errors.New("expected native MySQL protocol10 greeting")
				}
				continue
			}
			if len(payload) == 0 {
				if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
					return err
				}
				return errors.New("empty authentication response")
			}
			if payload[0] == 0xff {
				if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
					return err
				}
				return errors.New("server rejected authentication")
			}
			if payload[0] == 0x00 {
				if packet.seq < 2 || flags&registrationNativeCommitClientProtocol4120261108 == 0 || !registrationNativeCommitIsOK20261108(payload, flags) {
					if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
						return err
					}
					return errors.New("malformed protocol41 authentication OK")
				}
				// Publish before delivery: the client can send COMMIT as soon as
				// it receives these bytes, even before our Write returns.
				p.mu.Lock()
				p.handshakeComplete = true
				p.mu.Unlock()
			}
			if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
				return err
			}
			if payload[0] == 0x00 {
				p.mu.Lock()
				p.eventLocked("plaintext handshake complete")
				p.mu.Unlock()
			}
			continue
		}
		if pending == nil {
			if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
				return err
			}
			continue
		}

		// A fast server must not outrun completion of the whole COMMIT write.
		select {
		case <-pending.forwardDone:
		case <-p.closed:
			return nil
		}
		p.mu.Lock()
		forwarded := pending.forwarded
		if forwarded {
			p.ledger.ReplyPacketLength = len(packet.wire)
			p.ledger.ReplyPacketSHA256 = registrationNativeCommitPacketHash20261108(packet)
			p.ledger.ReplyPacketWire = append([]byte(nil), packet.wire...)
			p.eventLocked("complete COMMIT response received")
		}
		p.mu.Unlock()
		if !forwarded {
			return errors.New("COMMIT response arrived without a completed forward")
		}
		if packet.seq != 1 || !registrationNativeCommitIsOK20261108(payload, flags) {
			if err := registrationNativeCommitWritePacket20261108(client, packet); err != nil {
				return err
			}
			return errors.New("COMMIT response was not a complete sequence1 protocol41 OK")
		}
		p.mu.Lock()
		p.ledger.ServerOK = true
		p.ledger.Dropped = true
		p.ledger.ReplyDropped = true
		p.eventLocked("server OK verified and withheld")
		p.mu.Unlock()
		// Keep both owned sockets open. The actor's configured ReadTimeout,
		// not an injected EOF, must end its COMMIT wait before caller Close.
		<-p.closed
		return nil
	}
}

func registrationNativeCommitLengthEncoded20261108(payload []byte, pos int) (uint64, int, bool) {
	if pos < 0 || pos >= len(payload) {
		return 0, pos, false
	}
	marker := payload[pos]
	pos++
	width := 0
	switch marker {
	case 0xfb, 0xff:
		return 0, pos, false
	case 0xfc:
		width = 2
	case 0xfd:
		width = 3
	case 0xfe:
		width = 8
	default:
		return uint64(marker), pos, true
	}
	if len(payload)-pos < width {
		return 0, pos, false
	}
	var value uint64
	for i := 0; i < width; i++ {
		value |= uint64(payload[pos+i]) << (8 * i)
	}
	return value, pos + width, true
}

func registrationNativeCommitSkipEncodedString20261108(payload []byte, pos int) (int, bool) {
	length, next, ok := registrationNativeCommitLengthEncoded20261108(payload, pos)
	if !ok || length > uint64(len(payload)-next) {
		return pos, false
	}
	return next + int(length), true
}

func registrationNativeCommitIsOK20261108(payload []byte, flags uint32) bool {
	if len(payload) == 0 || payload[0] != 0x00 {
		return false
	}
	_, pos, ok := registrationNativeCommitLengthEncoded20261108(payload, 1)
	if !ok {
		return false
	}
	_, pos, ok = registrationNativeCommitLengthEncoded20261108(payload, pos)
	if !ok || len(payload)-pos < 4 {
		return false
	}
	status := binary.LittleEndian.Uint16(payload[pos : pos+2])
	pos += 4 // Protocol41 status and warning count, without value assumptions.
	if flags&registrationNativeCommitClientSessionTrack20261108 == 0 {
		return true // The remaining protocol41 info is an EOF-terminated string.
	}
	const sessionStateChanged uint16 = 1 << 14
	if pos == len(payload) {
		return status&sessionStateChanged == 0
	}
	pos, ok = registrationNativeCommitSkipEncodedString20261108(payload, pos)
	if !ok {
		return false
	}
	if status&sessionStateChanged != 0 {
		pos, ok = registrationNativeCommitSkipEncodedString20261108(payload, pos)
		if !ok {
			return false
		}
	}
	return pos == len(payload)
}

func (mode registrationNativeCommitProxyMode20261108) String() string {
	switch mode {
	case registrationNativeCommitBeforeForward20261108:
		return "before-forward"
	case registrationNativeCommitAfterServerOK20261108:
		return "after-server-ok"
	default:
		return fmt.Sprintf("unsupported-%d", uint8(mode))
	}
}
