package terminal

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"strconv"

	"golang.org/x/crypto/ssh"
)

// HostKeyFingerprint returns the OpenSSH SHA256 fingerprint for a server key.
func HostKeyFingerprint(key ssh.PublicKey) string {
	if key == nil {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}

// PinnedHostKeyCallback accepts only the exact host key explicitly trusted by the owner.
func PinnedHostKeyCallback(pinned []byte) (ssh.HostKeyCallback, error) {
	if len(pinned) == 0 {
		return nil, errors.New("SSH host key has not been trusted; verify its fingerprint before trusting it")
	}
	return func(_ string, _ net.Addr, key ssh.PublicKey) error { return VerifyPinnedHostKey(pinned, key) }, nil
}

func VerifyPinnedHostKey(pinned []byte, presented ssh.PublicKey) error {
	if len(pinned) == 0 {
		return errors.New("SSH host key has not been trusted")
	}
	if presented == nil || subtle.ConstantTimeCompare(pinned, presented.Marshal()) != 1 {
		got := HostKeyFingerprint(presented)
		return fmt.Errorf("SSH host key mismatch; presented fingerprint %s; connection refused", got)
	}
	return nil
}

// ProbeHostKey retrieves the presented public key without authenticating or trusting it.
func (m *Manager) ProbeHostKey(ctx context.Context, hostname string, port int, username string) (ssh.PublicKey, error) {
	address := net.JoinHostPort(hostname, strconv.Itoa(port))
	conn, err := (&net.Dialer{Timeout: m.timeout}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("SSH connection failed: %w", err)
	}
	defer conn.Close()
	var presented ssh.PublicKey
	config := &ssh.ClientConfig{User: username, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error { presented = key; return nil }, Timeout: m.timeout}
	client, chans, reqs, handshakeErr := ssh.NewClientConn(conn, address, config)
	if client != nil {
		_ = client.Close()
	}
	_ = chans
	_ = reqs
	if presented == nil {
		return nil, fmt.Errorf("could not obtain SSH host key: %w", handshakeErr)
	}
	return presented, nil
}

// ProbeHostKeyVia retrieves the target key through its configured, already-trusted jump chain.
// The target key is observed but never accepted as trusted or used for authentication.
func (m *Manager) ProbeHostKeyVia(ctx context.Context, host HostConfig) (ssh.PublicKey, error) {
	if len(host.JumpHosts) == 0 {
		return m.ProbeHostKey(ctx, host.Hostname, host.Port, host.Username)
	}
	if err := ValidateJumpChain(host); err != nil {
		return nil, err
	}
	clients := make([]*ssh.Client, 0, len(host.JumpHosts))
	agents := make([]net.Conn, 0, len(host.JumpHosts))
	defer func() {
		for i := len(clients) - 1; i >= 0; i-- {
			_ = clients[i].Close()
		}
		for _, c := range agents {
			_ = c.Close()
		}
	}()
	var via *ssh.Client
	for _, jump := range host.JumpHosts {
		client, agentConn, err := m.dialSSH(ctx, jump, via)
		if err != nil {
			return nil, fmt.Errorf("SSH jump host %q connection failed: %w", jump.ID, err)
		}
		clients = append(clients, client)
		if agentConn != nil {
			agents = append(agents, agentConn)
		}
		via = client
	}
	address := net.JoinHostPort(host.Hostname, strconv.Itoa(host.Port))
	conn, err := via.Dial("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("could not reach SSH target through jump host: %w", err)
	}
	defer conn.Close()
	var presented ssh.PublicKey
	config := &ssh.ClientConfig{User: host.Username, Timeout: m.timeout, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error { presented = key; return nil }}
	client, channels, requests, handshakeErr := ssh.NewClientConn(conn, address, config)
	if client != nil {
		_ = client.Close()
	}
	_ = channels
	_ = requests
	if presented == nil {
		return nil, fmt.Errorf("could not obtain SSH host key: %w", handshakeErr)
	}
	return presented, nil
}
