package terminal

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
)

var errHostKeyUntrusted = errors.New("SSH host key is not trusted")

type DiagnosticPhase struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Duration int64  `json:"duration_ms"`
	Message  string `json:"message,omitempty"`
}

type ConnectionDiagnostic struct {
	Hostname    string            `json:"hostname"`
	Port        int               `json:"port"`
	CheckedAt   time.Time         `json:"checked_at"`
	Address     string            `json:"address,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Algorithm   string            `json:"algorithm,omitempty"`
	HostKey     string            `json:"host_key_status"`
	Phases      []DiagnosticPhase `json:"phases"`
}

func HostKeyDiagnosticState(pinned []byte, presented ssh.PublicKey) string {
	if presented == nil {
		return "unavailable"
	}
	if len(pinned) == 0 {
		return "untrusted"
	}
	if VerifyPinnedHostKey(pinned, presented) != nil {
		return "changed"
	}
	return "trusted"
}

// Diagnose performs DNS, TCP, SSH host-key and (only after pin verification) authentication checks.
func (m *Manager) Diagnose(ctx context.Context, host HostConfig) ConnectionDiagnostic {
	ctx, cancel := context.WithTimeout(ctx, m.timeout*3)
	defer cancel()
	result := ConnectionDiagnostic{Hostname: host.Hostname, Port: host.Port, CheckedAt: time.Now().UTC(), HostKey: "unavailable", Phases: make([]DiagnosticPhase, 0, 4)}
	start := time.Now()
	ips, err := net.DefaultResolver.LookupHost(ctx, host.Hostname)
	phase := DiagnosticPhase{Name: "dns", Duration: time.Since(start).Milliseconds()}
	if err != nil {
		phase.Status = "failed"
		phase.Message = "DNS lookup failed"
		result.Phases = append(result.Phases, phase)
		return result
	}
	phase.Status = "passed"
	phase.Message = "Hostname resolved"
	result.Address = ips[0]
	result.Phases = append(result.Phases, phase)

	address := net.JoinHostPort(host.Hostname, strconv.Itoa(host.Port))
	start = time.Now()
	conn, err := (&net.Dialer{Timeout: m.timeout}).DialContext(ctx, "tcp", address)
	phase = DiagnosticPhase{Name: "tcp", Duration: time.Since(start).Milliseconds()}
	if err != nil {
		phase.Status = "failed"
		phase.Message = "TCP connection failed"
		result.Phases = append(result.Phases, phase)
		return result
	}
	phase.Status = "passed"
	phase.Message = "TCP port is reachable"
	result.Phases = append(result.Phases, phase)

	auth, agentConn, authErr := sshAuth(host)
	if authErr != nil {
		_ = conn.Close()
		result.Phases = append(result.Phases, DiagnosticPhase{Name: "authentication", Status: "failed", Message: "SSH authentication configuration is unavailable"})
		return result
	}
	if agentConn != nil {
		defer agentConn.Close()
	}
	var presented ssh.PublicKey
	var callbackErr error
	config := &ssh.ClientConfig{User: host.Username, Auth: []ssh.AuthMethod{auth}, Timeout: m.timeout, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		presented = key
		if len(host.TrustedHostKey) == 0 {
			callbackErr = errHostKeyUntrusted
			return callbackErr
		}
		callbackErr = VerifyPinnedHostKey(host.TrustedHostKey, key)
		return callbackErr
	}}
	start = time.Now()
	client, chans, reqs, handshakeErr := ssh.NewClientConn(conn, address, config)
	phase = DiagnosticPhase{Name: "ssh_handshake", Duration: time.Since(start).Milliseconds()}
	if presented != nil {
		result.Fingerprint = HostKeyFingerprint(presented)
		result.Algorithm = presented.Type()
	}
	result.HostKey = HostKeyDiagnosticState(host.TrustedHostKey, presented)
	if errors.Is(callbackErr, errHostKeyUntrusted) {
		phase.Status = "blocked"
		phase.Message = "Host key is not trusted; verify its fingerprint before trusting it"
		result.Phases = append(result.Phases, phase, DiagnosticPhase{Name: "authentication", Status: "skipped", Message: "Authentication was not attempted because the host key is untrusted"})
		_ = conn.Close()
		return result
	}
	if callbackErr != nil {
		phase.Status = "failed"
		phase.Message = "Host key verification failed; connection refused"
		result.Phases = append(result.Phases, phase, DiagnosticPhase{Name: "authentication", Status: "skipped", Message: "Authentication was blocked by host-key verification"})
		_ = conn.Close()
		return result
	}
	if handshakeErr != nil {
		phase.Status = "failed"
		phase.Message = "SSH handshake or authentication failed"
		result.Phases = append(result.Phases, phase, DiagnosticPhase{Name: "authentication", Status: "failed", Message: "SSH authentication failed"})
		_ = conn.Close()
		return result
	}
	phase.Status = "passed"
	phase.Message = "SSH host key verified and authentication succeeded"
	result.Phases = append(result.Phases, phase)
	result.Phases = append(result.Phases, DiagnosticPhase{Name: "authentication", Status: "passed", Message: "SSH authentication succeeded"})
	clientConn := ssh.NewClient(client, chans, reqs)
	_ = clientConn.Close()
	return result
}

func (d ConnectionDiagnostic) Summary() string {
	for _, phase := range d.Phases {
		if phase.Status == "failed" || phase.Status == "blocked" {
			return fmt.Sprintf("%s: %s", phase.Name, phase.Message)
		}
	}
	return "All connection checks passed"
}
