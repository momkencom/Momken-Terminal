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
	Name        string `json:"name"`
	Host        string `json:"host,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Algorithm   string `json:"algorithm,omitempty"`
	Status      string `json:"status"`
	Duration    int64  `json:"duration_ms"`
	Message     string `json:"message,omitempty"`
}

type ConnectionDiagnostic struct {
	Hostname    string            `json:"hostname"`
	Port        int               `json:"port"`
	CheckedAt   time.Time         `json:"checked_at"`
	Address     string            `json:"address,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Algorithm   string            `json:"algorithm,omitempty"`
	HostKey     string            `json:"host_key_status"`
	HostKeyHost string            `json:"host_key_host,omitempty"`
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

// DiagnosticChain returns the SSH hops in connection order, ending with the target.
func DiagnosticChain(target HostConfig) ([]HostConfig, error) {
	if err := ValidateJumpChain(target); err != nil {
		return nil, err
	}
	chain := make([]HostConfig, 0, len(target.JumpHosts)+1)
	chain = append(chain, target.JumpHosts...)
	chain = append(chain, target)
	return chain, nil
}

// Diagnose checks each jump host in order and only reaches/authenticates the next hop
// after the previous hop's exact pinned host key and SSH authentication succeed.
func (m *Manager) Diagnose(ctx context.Context, host HostConfig) ConnectionDiagnostic {
	chain, chainErr := DiagnosticChain(host)
	result := ConnectionDiagnostic{Hostname: host.Hostname, Port: host.Port, CheckedAt: time.Now().UTC(), HostKey: "unavailable", Phases: make([]DiagnosticPhase, 0, (len(host.JumpHosts)+1)*4)}
	if chainErr != nil {
		result.Phases = append(result.Phases, DiagnosticPhase{Name: "jump_chain", Status: "failed", Message: "SSH jump chain configuration is invalid"})
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, m.timeout*time.Duration(len(chain)*3+1))
	defer cancel()
	clients := make([]*ssh.Client, 0, len(chain))
	agents := make([]net.Conn, 0, len(chain))
	defer func() {
		for i := len(clients) - 1; i >= 0; i-- {
			_ = clients[i].Close()
		}
		for _, c := range agents {
			_ = c.Close()
		}
	}()
	var via *ssh.Client
	for i, hop := range chain {
		label := "target"
		if i < len(chain)-1 {
			label = fmt.Sprintf("jump_%d", i+1)
		}
		address := net.JoinHostPort(hop.Hostname, strconv.Itoa(hop.Port))
		if i == 0 {
			start := time.Now()
			ips, err := net.DefaultResolver.LookupHost(ctx, hop.Hostname)
			phase := DiagnosticPhase{Name: label + "_dns", Host: hop.Hostname, Duration: time.Since(start).Milliseconds()}
			if err != nil {
				phase.Status = "failed"
				phase.Message = "DNS lookup failed for first reachable SSH hop"
				result.Phases = append(result.Phases, phase)
				return result
			}
			phase.Status = "passed"
			phase.Message = "Hostname resolved from API server"
			result.Address = ips[0]
			result.Phases = append(result.Phases, phase)
		} else {
			result.Phases = append(result.Phases, DiagnosticPhase{Name: label + "_dns", Host: hop.Hostname, Status: "delegated", Message: "Hostname resolution is performed by the preceding SSH server"})
		}
		start := time.Now()
		var conn net.Conn
		var err error
		if via == nil {
			conn, err = (&net.Dialer{Timeout: m.timeout}).DialContext(ctx, "tcp", address)
		} else {
			conn, err = via.Dial("tcp", address)
		}
		phase := DiagnosticPhase{Name: label + "_tcp", Host: hop.Hostname, Duration: time.Since(start).Milliseconds()}
		if err != nil {
			phase.Status = "failed"
			phase.Message = "TCP connection to this SSH hop failed"
			result.Phases = append(result.Phases, phase)
			return result
		}
		phase.Status = "passed"
		if via == nil {
			phase.Message = "TCP port is reachable from API server"
		} else {
			phase.Message = "TCP port is reachable through preceding SSH hop"
		}
		result.Phases = append(result.Phases, phase)

		auth, agentConn, authErr := sshAuth(hop)
		if authErr != nil {
			_ = conn.Close()
			result.Phases = append(result.Phases, DiagnosticPhase{Name: label + "_host_key", Host: hop.Hostname, Status: "skipped", Message: "Host key handshake was not attempted because SSH authentication configuration is unavailable"}, DiagnosticPhase{Name: label + "_authentication", Host: hop.Hostname, Status: "failed", Message: "SSH authentication configuration is unavailable"})
			return result
		}
		if agentConn != nil {
			agents = append(agents, agentConn)
		}
		var presented ssh.PublicKey
		var callbackErr error
		start = time.Now()
		var hostKeyDuration int64
		config := &ssh.ClientConfig{User: hop.Username, Auth: []ssh.AuthMethod{auth}, Timeout: m.timeout, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			presented = key
			if len(hop.TrustedHostKey) == 0 {
				callbackErr = errHostKeyUntrusted
			} else {
				callbackErr = VerifyPinnedHostKey(hop.TrustedHostKey, key)
			}
			hostKeyDuration = time.Since(start).Milliseconds()
			return callbackErr
		}}
		sshConn, chans, reqs, handshakeErr := ssh.NewClientConn(conn, address, config)
		hostPhase := DiagnosticPhase{Name: label + "_host_key", Host: hop.Hostname, Duration: hostKeyDuration}
		if presented == nil {
			hostPhase.Duration = time.Since(start).Milliseconds()
		}
		if presented != nil {
			fingerprint := HostKeyFingerprint(presented)
			hostPhase.Fingerprint = fingerprint
			hostPhase.Algorithm = presented.Type()
			if i == len(chain)-1 {
				result.Fingerprint = fingerprint
				result.Algorithm = presented.Type()
			}
			result.HostKey = HostKeyDiagnosticState(hop.TrustedHostKey, presented)
			result.HostKeyHost = hop.Hostname
		}
		if errors.Is(callbackErr, errHostKeyUntrusted) {
			hostPhase.Status = "blocked"
			hostPhase.Message = "Host key is not trusted; verify its fingerprint before trusting it"
			result.Phases = append(result.Phases, hostPhase, DiagnosticPhase{Name: label + "_authentication", Host: hop.Hostname, Status: "skipped", Message: "Authentication was not attempted because this hop's host key is untrusted"})
			_ = conn.Close()
			return result
		}
		if callbackErr != nil {
			hostPhase.Status = "failed"
			hostPhase.Message = "Host key verification failed; connection refused"
			result.Phases = append(result.Phases, hostPhase, DiagnosticPhase{Name: label + "_authentication", Host: hop.Hostname, Status: "skipped", Message: "Authentication was blocked by host-key verification"})
			_ = conn.Close()
			return result
		}
		if presented == nil {
			hostPhase.Status = "failed"
			hostPhase.Message = "SSH host key was not received"
			result.Phases = append(result.Phases, hostPhase, DiagnosticPhase{Name: label + "_authentication", Host: hop.Hostname, Status: "skipped", Message: "SSH authentication could not start"})
			_ = conn.Close()
			return result
		}
		hostPhase.Status = "passed"
		hostPhase.Message = "Presented host key matches the explicitly trusted pin"
		result.Phases = append(result.Phases, hostPhase)
		authDuration := time.Since(start).Milliseconds() - hostKeyDuration
		if authDuration < 0 {
			authDuration = 0
		}
		authPhase := DiagnosticPhase{Name: label + "_authentication", Host: hop.Hostname, Duration: authDuration}
		if handshakeErr != nil {
			authPhase.Status = "failed"
			authPhase.Message = "SSH authentication failed"
			result.Phases = append(result.Phases, authPhase)
			_ = conn.Close()
			return result
		}
		authPhase.Status = "passed"
		authPhase.Message = "SSH authentication succeeded"
		result.Phases = append(result.Phases, authPhase)
		client := ssh.NewClient(sshConn, chans, reqs)
		clients = append(clients, client)
		via = client
	}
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
