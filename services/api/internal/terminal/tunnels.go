package terminal

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TunnelConfig struct {
	Type            string `json:"type"`
	ListenHost      string `json:"listen_host"`
	ListenPort      int    `json:"listen_port"`
	TargetHost      string `json:"target_host,omitempty"`
	TargetPort      int    `json:"target_port,omitempty"`
	AllowPublicBind bool   `json:"allow_public_bind,omitempty"`
}

type TunnelInfo struct {
	ID string `json:"id"`
	TunnelConfig
	State     string    `json:"state"`
	Address   string    `json:"address"`
	StartedAt time.Time `json:"started_at"`
}

type activeTunnel struct {
	info     TunnelInfo
	listener net.Listener
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	closed   bool
	once     sync.Once
}

func ValidateTunnelConfig(c TunnelConfig) error {
	if c.Type != "local" && c.Type != "remote" && c.Type != "dynamic" {
		return errors.New("tunnel type must be local, remote, or dynamic")
	}
	if c.ListenPort < 1 || c.ListenPort > 65535 {
		return errors.New("listen port must be between 1 and 65535")
	}
	if strings.TrimSpace(c.ListenHost) == "" {
		c.ListenHost = "127.0.0.1"
	}
	if (c.Type == "local" || c.Type == "dynamic") && !isLoopback(c.ListenHost) {
		return errors.New("local and SOCKS listeners must bind to loopback")
	}
	if c.Type == "remote" && !isLoopback(c.ListenHost) && !c.AllowPublicBind {
		return errors.New("non-loopback remote bind requires explicit approval")
	}
	if c.Type != "dynamic" {
		if strings.TrimSpace(c.TargetHost) == "" || c.TargetPort < 1 || c.TargetPort > 65535 {
			return errors.New("target host and port are required")
		}
	}
	if strings.ContainsAny(c.TargetHost, "/\\\x00") {
		return errors.New("invalid target host")
	}
	return nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func (s *Session) AddTunnel(cfg TunnelConfig) (TunnelInfo, error) {
	cfg.ListenHost = strings.TrimSpace(cfg.ListenHost)
	cfg.TargetHost = strings.TrimSpace(cfg.TargetHost)
	if cfg.ListenHost == "" {
		cfg.ListenHost = "127.0.0.1"
	}
	if err := ValidateTunnelConfig(cfg); err != nil {
		return TunnelInfo{}, err
	}
	select {
	case <-s.done:
		return TunnelInfo{}, errors.New("terminal session is closed")
	default:
	}
	if cfg.ListenHost == "" {
		cfg.ListenHost = "127.0.0.1"
	}
	var listener net.Listener
	var err error
	address := net.JoinHostPort(cfg.ListenHost, strconv.Itoa(cfg.ListenPort))
	if cfg.Type == "remote" {
		listener, err = s.client.Listen("tcp", address)
	} else {
		listener, err = net.Listen("tcp", address)
	}
	if err != nil {
		return TunnelInfo{}, fmt.Errorf("could not start tunnel listener: %w", err)
	}
	var idBytes [12]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		_ = listener.Close()
		return TunnelInfo{}, errors.New("could not allocate tunnel id")
	}
	id := fmt.Sprintf("tun-%x", idBytes[:])
	info := TunnelInfo{ID: id, TunnelConfig: cfg, State: "active", Address: listener.Addr().String(), StartedAt: time.Now().UTC()}
	tunnel := &activeTunnel{info: info, listener: listener, conns: make(map[net.Conn]struct{})}
	s.tunnelMu.Lock()
	select {
	case <-s.done:
		s.tunnelMu.Unlock()
		_ = listener.Close()
		return TunnelInfo{}, errors.New("terminal session is closed")
	default:
	}
	if s.tunnels == nil {
		s.tunnels = make(map[string]*activeTunnel)
	}
	if len(s.tunnels) >= 16 {
		s.tunnelMu.Unlock()
		_ = listener.Close()
		return TunnelInfo{}, errors.New("maximum of 16 tunnels per SSH session reached")
	}
	s.tunnels[id] = tunnel
	s.tunnelMu.Unlock()
	go s.serveTunnel(tunnel)
	return info, nil
}

func (s *Session) serveTunnel(t *activeTunnel) {
	defer s.removeTunnel(t.info.ID, t)
	for {
		conn, err := t.listener.Accept()
		if err != nil {
			return
		}
		if !t.track(conn) {
			continue
		}
		go func(local net.Conn) {
			defer t.untrack(local)
			defer local.Close()
			var remote net.Conn
			var err error
			target := net.JoinHostPort(t.info.TargetHost, strconv.Itoa(t.info.TargetPort))
			switch t.info.Type {
			case "dynamic":
				remote, err = s.socksConnect(local)
			case "remote":
				// The remote sshd accepts the forwarded connection; the target is local to this API process.
				remote, err = net.DialTimeout("tcp", target, 10*time.Second)
			default:
				// Local forwarding targets are reached from the SSH server side.
				remote, err = s.client.Dial("tcp", target)
			}
			if err != nil {
				return
			}
			defer remote.Close()
			bridge(local, remote)
		}(conn)
	}
}

func bridge(a, b net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(b, a)
		if tcp, ok := b.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(a, b)
		if tcp, ok := a.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
}

func (s *Session) socksConnect(conn net.Conn) (net.Conn, error) {
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer conn.SetDeadline(time.Time{})
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil || header[0] != 5 {
		return nil, errors.New("invalid SOCKS5 greeting")
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return nil, err
	}
	noAuth := false
	for _, m := range methods {
		if m == 0 {
			noAuth = true
		}
	}
	if !noAuth {
		_, _ = conn.Write([]byte{5, 0xff})
		return nil, errors.New("SOCKS5 no-auth method required")
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return nil, err
	}
	req := make([]byte, 4)
	if _, err := io.ReadFull(conn, req); err != nil {
		return nil, err
	}
	if req[0] != 5 || req[1] != 1 || req[2] != 0 {
		return nil, errors.New("SOCKS5 CONNECT is the only supported command")
	}
	var host string
	switch req[3] {
	case 1:
		b := make([]byte, 4)
		if _, err := io.ReadFull(conn, b); err != nil {
			return nil, err
		}
		host = net.IP(b).String()
	case 4:
		b := make([]byte, 16)
		if _, err := io.ReadFull(conn, b); err != nil {
			return nil, err
		}
		host = net.IP(b).String()
	case 3:
		n := []byte{0}
		if _, err := io.ReadFull(conn, n); err != nil {
			return nil, err
		}
		b := make([]byte, int(n[0]))
		if _, err := io.ReadFull(conn, b); err != nil {
			return nil, err
		}
		host = string(b)
	default:
		return nil, errors.New("unsupported SOCKS5 address type")
	}
	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBytes); err != nil {
		return nil, err
	}
	port := binary.BigEndian.Uint16(portBytes)
	remote, err := s.client.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		_, _ = conn.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
		return nil, err
	}
	_, err = conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	if err != nil {
		_ = remote.Close()
		return nil, err
	}
	return remote, nil
}

func (s *Session) ListTunnels() []TunnelInfo {
	s.tunnelMu.Lock()
	defer s.tunnelMu.Unlock()
	out := make([]TunnelInfo, 0, len(s.tunnels))
	for _, t := range s.tunnels {
		out = append(out, t.info)
	}
	return out
}

func (s *Session) CloseTunnel(id string) bool {
	s.tunnelMu.Lock()
	t := s.tunnels[id]
	if t != nil {
		delete(s.tunnels, id)
	}
	s.tunnelMu.Unlock()
	if t == nil {
		return false
	}
	t.close()
	return true
}

func (s *Session) removeTunnel(id string, expected *activeTunnel) {
	s.tunnelMu.Lock()
	if s.tunnels[id] == expected {
		delete(s.tunnels, id)
	}
	s.tunnelMu.Unlock()
	expected.close()
}

func (t *activeTunnel) track(conn net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		_ = conn.Close()
		return false
	}
	t.conns[conn] = struct{}{}
	return true
}

func (t *activeTunnel) untrack(conn net.Conn) {
	t.mu.Lock()
	delete(t.conns, conn)
	t.mu.Unlock()
}

func (t *activeTunnel) close() {
	t.once.Do(func() {
		t.mu.Lock()
		t.closed = true
		_ = t.listener.Close()
		for conn := range t.conns {
			_ = conn.Close()
		}
		t.conns = make(map[net.Conn]struct{})
		t.mu.Unlock()
	})
}
