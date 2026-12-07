package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

type HostConfig struct {
	ID             string
	JumpHosts      []HostConfig
	Hostname       string
	Port           int
	Username       string
	AuthType       string
	ConnectionType string
	AgentOnline    bool
	Credential     string
	TrustedHostKey []byte
}

type Manager struct {
	mu         sync.RWMutex
	sessions   map[string]*Session
	knownHosts string
	timeout    time.Duration
}

type Session struct {
	id             string
	client         *ssh.Client
	session        *ssh.Session
	stdin          io.WriteCloser
	agentConn      net.Conn
	jumpClients    []*ssh.Client
	agentConns     []net.Conn
	output         chan []byte
	outputMu       sync.Mutex
	outputBuffer   []byte
	outputOffset   int64
	outputSequence int64
	done           chan struct{}
	closeOnce      sync.Once
	writeMu        sync.Mutex
	tunnelMu       sync.Mutex
	tunnels        map[string]*activeTunnel
}

func NewManager(knownHostsPath string) *Manager {
	if knownHostsPath == "" {
		if home, err := os.UserHomeDir(); err == nil {
			knownHostsPath = filepath.Join(home, ".ssh", "known_hosts")
		}
	}
	return &Manager{
		sessions:   make(map[string]*Session),
		knownHosts: knownHostsPath,
		timeout:    10 * time.Second,
	}
}

func (m *Manager) Start(ctx context.Context, id string, host HostConfig, size Dimensions) (*Session, error) {
	if id == "" {
		return nil, errors.New("session id is required")
	}
	if err := size.Validate(); err != nil {
		return nil, err
	}
	if host.Hostname == "" || host.Username == "" || host.Port < 1 || host.Port > 65535 {
		return nil, errors.New("invalid SSH host configuration")
	}
	if err := ValidateJumpChain(host); err != nil {
		return nil, err
	}
	jumpClients := make([]*ssh.Client, 0, len(host.JumpHosts))
	agentConns := make([]net.Conn, 0, len(host.JumpHosts)+1)
	var via *ssh.Client
	for _, jump := range host.JumpHosts {
		jumpClient, agentConn, connectErr := m.dialSSH(ctx, jump, via)
		if connectErr != nil {
			for _, c := range jumpClients {
				_ = c.Close()
			}
			for _, c := range agentConns {
				_ = c.Close()
			}
			return nil, fmt.Errorf("SSH jump host %q connection failed: %w", jump.ID, connectErr)
		}
		jumpClients = append(jumpClients, jumpClient)
		if agentConn != nil {
			agentConns = append(agentConns, agentConn)
		}
		via = jumpClient
	}
	client, agentConn, err := m.dialSSH(ctx, host, via)
	if err != nil {
		for _, c := range jumpClients {
			_ = c.Close()
		}
		for _, c := range agentConns {
			_ = c.Close()
		}
		return nil, err
	}
	if agentConn != nil {
		agentConns = append(agentConns, agentConn)
	}
	chainTransferred := false
	defer func() {
		if chainTransferred {
			return
		}
		_ = client.Close()
		for i := len(jumpClients) - 1; i >= 0; i-- {
			_ = jumpClients[i].Close()
		}
		for _, conn := range agentConns {
			_ = conn.Close()
		}
	}()
	sshSession, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, fmt.Errorf("could not create SSH session: %w", err)
	}
	stdin, err := sshSession.StdinPipe()
	if err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, fmt.Errorf("could not open SSH stdin: %w", err)
	}
	stdout, err := sshSession.StdoutPipe()
	if err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, fmt.Errorf("could not open SSH stdout: %w", err)
	}
	stderr, err := sshSession.StderrPipe()
	if err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, fmt.Errorf("could not open SSH stderr: %w", err)
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sshSession.RequestPty("xterm-256color", size.Rows, size.Cols, modes); err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, fmt.Errorf("remote host rejected PTY request: %w", err)
	}
	if err := sshSession.Shell(); err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, fmt.Errorf("could not start remote shell: %w", err)
	}

	active := &Session{
		id: id, client: client, session: sshSession, stdin: stdin, jumpClients: jumpClients, agentConns: agentConns,
		output: make(chan []byte, 128), done: make(chan struct{}),
	}
	m.mu.Lock()
	if _, exists := m.sessions[id]; exists {
		m.mu.Unlock()
		active.Close()
		return nil, errors.New("session already exists")
	}
	m.sessions[id] = active
	m.mu.Unlock()
	chainTransferred = true

	go active.copyOutput(stdout)
	go active.copyOutput(stderr)
	go active.keepAlive(m, id)
	go func() { _ = sshSession.Wait(); m.remove(id, active); active.finish() }()
	return active, nil
}

func (m *Manager) dialSSH(ctx context.Context, host HostConfig, via *ssh.Client) (*ssh.Client, net.Conn, error) {
	callback, err := m.hostKeyCallback(host.TrustedHostKey)
	if err != nil {
		return nil, nil, err
	}
	auth, agentConn, err := sshAuth(host)
	if err != nil {
		return nil, nil, err
	}
	address := net.JoinHostPort(host.Hostname, strconv.Itoa(host.Port))
	var conn net.Conn
	if via != nil {
		conn, err = via.Dial("tcp", address)
	} else {
		conn, err = (&net.Dialer{Timeout: m.timeout}).DialContext(ctx, "tcp", address)
	}
	if err != nil {
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, nil, fmt.Errorf("SSH connection failed: %w", err)
	}
	config := &ssh.ClientConfig{User: host.Username, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: callback, Timeout: m.timeout}
	sshConn, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		_ = conn.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, nil, fmt.Errorf("SSH handshake failed: %w", err)
	}
	return ssh.NewClient(sshConn, channels, requests), agentConn, nil
}

func (m *Manager) hostKeyCallback(pinned []byte) (ssh.HostKeyCallback, error) {
	if len(pinned) > 0 {
		return PinnedHostKeyCallback(pinned)
	}
	if m.knownHosts == "" {
		return nil, errors.New("SSH known_hosts path is not configured")
	}
	if _, err := os.Stat(m.knownHosts); err != nil {
		return nil, fmt.Errorf("SSH host verification file is unavailable (%s); add and verify the host key first", m.knownHosts)
	}
	callback, err := knownhosts.New(m.knownHosts)
	if err != nil {
		return nil, fmt.Errorf("could not load SSH host verification file: %w", err)
	}
	return callback, nil
}

func sshAuth(host HostConfig) (ssh.AuthMethod, net.Conn, error) {
	switch host.AuthType {
	case "password":
		if host.Credential == "" {
			return nil, nil, errors.New("SSH password is missing")
		}
		return ssh.Password(host.Credential), nil, nil
	case "private_key", "vault_key":
		if host.Credential == "" {
			return nil, nil, errors.New("SSH private key is missing")
		}
		signer, err := ssh.ParsePrivateKey([]byte(host.Credential))
		if err != nil {
			return nil, nil, fmt.Errorf("could not parse SSH private key (encrypted keys need to be unlocked first): %w", err)
		}
		return ssh.PublicKeys(signer), nil, nil
	case "agent":
		socket := os.Getenv("SSH_AUTH_SOCK")
		if socket == "" {
			return nil, nil, errors.New("SSH agent is not available on the API server")
		}
		conn, err := net.DialTimeout("unix", socket, 2*time.Second)
		if err != nil {
			return nil, nil, fmt.Errorf("could not connect to SSH agent: %w", err)
		}
		client := agent.NewClient(conn)
		return ssh.PublicKeysCallback(client.Signers), conn, nil
	default:
		return nil, nil, errors.New("unsupported SSH authentication method")
	}
}

func (m *Manager) Get(id string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, ok := m.sessions[id]
	return session, ok
}

func (m *Manager) Close(id string) {
	m.mu.Lock()
	session := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if session != nil {
		session.Close()
	}
}

func (m *Manager) remove(id string, expected *Session) {
	m.mu.Lock()
	if m.sessions[id] == expected {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
}

func (s *Session) keepAlive(m *Manager, id string) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
			if _, _, err := s.client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				m.remove(id, s)
				s.finish()
				return
			}
		}
	}
}

func (s *Session) ID() string            { return s.id }
func (s *Session) Output() <-chan []byte { return s.output }
func (s *Session) Done() <-chan struct{} { return s.done }

// ReadOutputSince returns buffered terminal bytes after an absolute byte cursor.
// The in-memory ring is bounded so an abandoned MCP reader cannot grow memory indefinitely.
func (s *Session) ReadOutputSince(cursor int64, maxBytes int) ([]byte, int64) {
	if maxBytes <= 0 || maxBytes > 64<<10 {
		maxBytes = 64 << 10
	}
	s.outputMu.Lock()
	defer s.outputMu.Unlock()
	if cursor < s.outputOffset {
		cursor = s.outputOffset
	}
	end := s.outputOffset + int64(len(s.outputBuffer))
	if cursor > end {
		cursor = end
	}
	start := int(cursor - s.outputOffset)
	stop := start + maxBytes
	if stop > len(s.outputBuffer) {
		stop = len(s.outputBuffer)
	}
	data := append([]byte(nil), s.outputBuffer[start:stop]...)
	return data, cursor + int64(len(data))
}

func (s *Session) appendOutput(data []byte) {
	const maxBuffered = 1 << 20
	s.outputMu.Lock()
	s.outputBuffer = append(s.outputBuffer, data...)
	if len(s.outputBuffer) > maxBuffered {
		drop := len(s.outputBuffer) - maxBuffered
		s.outputBuffer = append([]byte(nil), s.outputBuffer[drop:]...)
		s.outputOffset += int64(drop)
	}
	s.outputSequence += int64(len(data))
	s.outputMu.Unlock()
}

func (s *Session) WriteInput(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if len(data) > 16*1024 {
		return errors.New("terminal input chunk is too large")
	}
	select {
	case <-s.done:
		return errors.New("terminal session is closed")
	default:
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.stdin.Write(data)
	return err
}

func (s *Session) Resize(size Dimensions) error {
	if err := size.Validate(); err != nil {
		return err
	}
	select {
	case <-s.done:
		return errors.New("terminal session is closed")
	default:
	}
	return s.session.WindowChange(size.Rows, size.Cols)
}

func (s *Session) copyOutput(reader io.Reader) {
	buffer := make([]byte, 4096)
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			chunk := append([]byte(nil), buffer[:n]...)
			s.appendOutput(chunk)
			select {
			case s.output <- chunk:
			case <-s.done:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *Session) Close() { s.finish() }

func (s *Session) finish() {
	s.closeOnce.Do(func() {
		s.tunnelMu.Lock()
		for _, tunnel := range s.tunnels {
			tunnel.close()
		}
		s.tunnels = make(map[string]*activeTunnel)
		s.tunnelMu.Unlock()
		close(s.done)
		_ = s.stdin.Close()
		_ = s.session.Close()
		_ = s.client.Close()
		for i := len(s.jumpClients) - 1; i >= 0; i-- {
			_ = s.jumpClients[i].Close()
		}
		for _, conn := range s.agentConns {
			_ = conn.Close()
		}
	})
}

// ListFiles opens a short-lived, host-key-verified SFTP connection and lists a remote directory.
func (m *Manager) ListFiles(ctx context.Context, host HostConfig, remotePath string) ([]FileEntry, string, error) {
	cleanPath, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return nil, "", err
	}
	sftpClient, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return nil, "", err
	}
	defer closeFn()
	return listFilesOnSFTP(sftpClient, cleanPath)
}

// ListFilesWithinRoots validates and lists through the same SFTP session.
func (m *Manager) ListFilesWithinRoots(ctx context.Context, host HostConfig, remotePath string, allowedRoots []string) ([]FileEntry, string, error) {
	client, closeFn, clean, err := m.openAllowedSFTP(ctx, host, remotePath, allowedRoots)
	if err != nil {
		return nil, "", err
	}
	defer closeFn()
	return listFilesOnSFTP(client, clean)
}

func listFilesOnSFTP(client *sftp.Client, cleanPath string) ([]FileEntry, string, error) {
	entries, err := client.ReadDir(cleanPath)
	if err != nil {
		return nil, "", fmt.Errorf("could not list remote directory: %w", err)
	}
	result := make([]FileEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() == "." || entry.Name() == ".." {
			continue
		}
		result = append(result, FileEntry{Name: entry.Name(), Path: path.Join(cleanPath, entry.Name()), IsDir: entry.IsDir(), Size: entry.Size(), ModifiedAt: entry.ModTime().UTC()})
	}
	return result, cleanPath, nil
}
