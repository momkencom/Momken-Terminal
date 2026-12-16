package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/agentfs"
	privilegedclient "github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged/client"
)

const version = "0.2.0"

var activeAgentTerminals sync.Map

type config struct {
	ServerURL                     string   `json:"server_url"`
	DeviceID                      string   `json:"device_id"`
	DeviceToken                   string   `json:"device_token"`
	PrivilegedBrokerSocket        string   `json:"privileged_broker_socket,omitempty"`
	LocalMCPExecutableRoots       []string `json:"local_mcp_executable_roots,omitempty"`
	LocalMCPWorkingDirectoryRoots []string `json:"local_mcp_working_directory_roots,omitempty"`
}
type enrollmentResponse struct {
	DeviceID     string `json:"device_id"`
	DeviceToken  string `json:"device_token"`
	PollInterval int    `json:"poll_interval_seconds"`
}
type command struct {
	ID             string          `json:"id"`
	Command        string          `json:"command"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	Kind           string          `json:"task_kind"`
	Payload        json.RawMessage `json:"payload"`
}
type result struct {
	ID       string `json:"id"`
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
	Error    string `json:"error,omitempty"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: momken-terminal-agent enroll|run [flags]")
	}
	switch args[0] {
	case "enroll":
		fs := flag.NewFlagSet("enroll", flag.ContinueOnError)
		server := fs.String("server", "", "Momken Terminal HTTPS URL")
		code := fs.String("code", "", "one-time enrollment code")
		configPath := fs.String("config", defaultConfigPath(), "agent config file")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *server == "" || *code == "" {
			return errors.New("--server and --code are required")
		}
		return enroll(*server, *code, *configPath)
	case "run":
		fs := flag.NewFlagSet("run", flag.ContinueOnError)
		configPath := fs.String("config", defaultConfigPath(), "agent config file")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		cfg, err := readConfig(*configPath)
		if err != nil {
			return err
		}
		return serve(cfg)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
func defaultConfigPath() string {
	if runtime.GOOS == "windows" {
		d, _ := os.UserConfigDir()
		return filepath.Join(d, "MomkenTerminal", "agent.json")
	}
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "momken-terminal", "agent.json")
}

const (
	maxAgentUploadBytes   int64 = 200 << 20
	maxAgentDownloadBytes int64 = 200 << 20
)

func client() *http.Client { return &http.Client{Timeout: 5 * time.Minute} }
func request(method, url, token string, body any) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Momken-Agent-Version", version)
	}
	return client().Do(req)
}
func enroll(server, code, path string) error {
	server = strings.TrimRight(server, "/")
	parsed, parseErr := url.Parse(server)
	if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1") {
		return errors.New("agent server must use HTTPS (localhost is allowed for testing)")
	}
	resp, err := request(http.MethodPost, server+"/agent/v1/enroll", "", map[string]string{"code": code, "version": version})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 201 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("enrollment failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out enrollmentResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return err
	}
	cfg := config{ServerURL: server, DeviceID: out.DeviceID, DeviceToken: out.DeviceToken}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(path, b, 0600); err != nil {
		return err
	}
	fmt.Printf("Device enrolled: %s\nConfig saved to: %s\nRun: momken-terminal-agent run\n", out.DeviceID, path)
	return nil
}
func readConfig(path string) (config, error) {
	var c config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	if err == nil && (c.ServerURL == "" || c.DeviceToken == "" || c.DeviceID == "") {
		err = errors.New("agent config is incomplete")
	}
	return c, err
}
func serve(cfg config) error {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return errors.New("this agent build supports Linux and macOS; Windows support is not available yet")
	}
	fmt.Printf("Momken Terminal Agent %s connected for device %s\n", version, cfg.DeviceID)
	for {
		resp, err := request(http.MethodGet, cfg.ServerURL+"/agent/v1/next", cfg.DeviceToken, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "poll failed: %v\n", err)
			time.Sleep(5 * time.Second)
			continue
		}
		if resp.StatusCode == http.StatusNoContent {
			resp.Body.Close()
			time.Sleep(3 * time.Second)
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized {
			resp.Body.Close()
			return errors.New("device credential revoked; re-enroll this device")
		}
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
			resp.Body.Close()
			fmt.Fprintf(os.Stderr, "poll status %d: %s\n", resp.StatusCode, b)
			time.Sleep(5 * time.Second)
			continue
		}
		var cmd command
		err = json.NewDecoder(resp.Body).Decode(&cmd)
		resp.Body.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid command: %v\n", err)
			continue
		}
		var out result
		if cmd.Kind == "terminal_open" {
			out = startAgentTerminal(cfg, cmd)
		} else if cmd.Kind == "job_exec" || cmd.Kind == "local_mcp_discover" || cmd.Kind == "local_mcp_call" {
			out = executeAgentJob(cfg, cmd)
		} else {
			out = executeTask(cfg, cmd)
		}
		r, err := request(http.MethodPost, cfg.ServerURL+"/agent/v1/result", cfg.DeviceToken, out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "result delivery failed: %v\n", err)
			time.Sleep(3 * time.Second)
			continue
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusNoContent {
			fmt.Fprintf(os.Stderr, "result rejected: HTTP %d\n", r.StatusCode)
		}
	}
}
func execute(c command) result {
	return executeWithEnvironment(c, c.Command, nil)
}

func executeWithEnvironment(c command, commandText string, environment map[string]string) result {
	return executeWithEnvironmentContext(context.Background(), c, commandText, environment)
}

func executeWithEnvironmentContext(parent context.Context, c command, commandText string, environment map[string]string) result {
	out := result{ID: c.ID, ExitCode: -1}
	if strings.TrimSpace(commandText) == "" || strings.ContainsRune(commandText, '\x00') || len(commandText) > 16*1024 {
		out.Error = "invalid command"
		return out
	}
	seconds := c.TimeoutSeconds
	if seconds < 1 {
		seconds = 15
	}
	if seconds > 60 {
		seconds = 60
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-lc", commandText)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	}
	cmd.WaitDelay = time.Second
	if len(environment) > 0 {
		cmd.Env = mergeEnvironment(os.Environ(), environment)
	}
	var buf bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &buf, n: 64 << 10}
	cmd.Stderr = &limitedWriter{w: &buf, n: 64 << 10}
	err := cmd.Run()
	out.Output = buf.String()
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			out.Error = "command cancelled"
		} else {
			out.Error = "command timed out"
		}
		return out
	}
	if err == nil {
		out.ExitCode = 0
		return out
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		out.ExitCode = ee.ExitCode()
		return out
	}
	out.Error = err.Error()
	return out
}

type limitedWriter struct {
	w io.Writer
	n int
}

func mergeEnvironment(base []string, extra map[string]string) []string {
	merged := make([]string, 0, len(base)+len(extra))
	for _, entry := range base {
		name, _, ok := strings.Cut(entry, "=")
		if _, replaced := extra[name]; ok && replaced {
			continue
		}
		merged = append(merged, entry)
	}
	for name, value := range extra {
		merged = append(merged, name+"="+value)
	}
	return merged
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n <= 0 {
		return len(p), nil
	}
	if len(p) > l.n {
		_, err := l.w.Write(p[:l.n])
		l.n = 0
		return len(p), err
	}
	n, err := l.w.Write(p)
	l.n -= n
	return len(p), err
}

func executePrivilegedTask(parent context.Context, cfg config, c command) result {
	out := result{ID: c.ID, ExitCode: -1}
	if runtime.GOOS != "linux" {
		out.Error = "privileged broker operations are supported on Linux only"
		return out
	}
	if strings.TrimSpace(cfg.PrivilegedBrokerSocket) == "" {
		out.Error = "privileged broker socket is not configured"
		return out
	}
	var payload struct {
		Envelope []byte `json:"envelope"`
	}
	if err := json.Unmarshal(c.Payload, &payload); err != nil || len(payload.Envelope) == 0 {
		out.Error = "invalid privileged operation envelope"
		return out
	}
	seconds := c.TimeoutSeconds
	if seconds < 1 || seconds > 25 {
		seconds = 25
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	output, err := privilegedclient.Execute(ctx, cfg.PrivilegedBrokerSocket, payload.Envelope)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.ExitCode = 0
	out.Output = string(output)
	return out
}

type fsPayload struct {
	Path           string `json:"path"`
	To             string `json:"to,omitempty"`
	ContentBase64  string `json:"content_base64,omitempty"`
	ExpectedSHA256 string `json:"expected_sha256,omitempty"`
	MaxBytes       int64  `json:"max_bytes,omitempty"`
}

func agentFilesystemRoot(euid int, home string) string {
	if euid == 0 {
		return string(os.PathSeparator)
	}
	return home
}

func executeAgentJob(cfg config, c command) result {
	ctx, cancel := context.WithCancel(context.Background())
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				endpoint := strings.TrimRight(cfg.ServerURL, "/") + "/agent/v1/tasks/" + url.PathEscape(c.ID)
				resp, err := request(http.MethodGet, endpoint, cfg.DeviceToken, nil)
				if err != nil {
					continue
				}
				var status struct {
					Cancelled bool `json:"cancelled"`
				}
				if resp.StatusCode == http.StatusOK {
					_ = json.NewDecoder(resp.Body).Decode(&status)
				}
				resp.Body.Close()
				if status.Cancelled {
					cancel()
					return
				}
			}
		}
	}()
	out := executeTaskContext(ctx, cfg, c)
	close(stop)
	cancel()
	return out
}

func executeTask(cfg config, c command) result {
	return executeTaskContext(context.Background(), cfg, c)
}

func executeTaskContext(ctx context.Context, cfg config, c command) result {
	if c.Kind == "" || c.Kind == "exec" {
		return execute(c)
	}
	if c.Kind == "privileged_operation" {
		return executePrivilegedTask(ctx, cfg, c)
	}
	if c.Kind == "local_mcp_discover" || c.Kind == "local_mcp_call" {
		var payload localMCPTaskPayload
		if err := json.Unmarshal(c.Payload, &payload); err != nil {
			return result{ID: c.ID, ExitCode: -1, Error: "invalid local MCP task payload"}
		}
		if c.Kind == "local_mcp_discover" {
			payload.Operation = "tools/list"
		} else {
			payload.Operation = "tools/call"
		}
		return executeLocalMCPTask(ctx, c, payload, cfg)
	}
	if c.Kind == "job_exec" {
		var payload struct {
			Command     string            `json:"command"`
			Environment map[string]string `json:"environment"`
		}
		if err := json.Unmarshal(c.Payload, &payload); err != nil || len(payload.Environment) > 64 {
			return result{ID: c.ID, ExitCode: -1, Error: "invalid Agent job payload"}
		}
		defer clear(payload.Environment)
		out := executeWithEnvironmentContext(ctx, c, payload.Command, payload.Environment)
		if out.ExitCode != 0 && out.Error == "" {
			out.Error = fmt.Sprintf("command exited with status %d", out.ExitCode)
		}
		return out
	}
	out := result{ID: c.ID, ExitCode: 0}
	var p fsPayload
	if err := json.Unmarshal(c.Payload, &p); err != nil {
		out.ExitCode = -1
		out.Error = "invalid filesystem task payload"
		return out
	}
	home, err := os.UserHomeDir()
	root := agentFilesystemRoot(os.Geteuid(), home)
	if err != nil && root == "" {
		out.ExitCode = -1
		out.Error = "could not resolve agent filesystem root"
		return out
	}
	if root == "" {
		out.ExitCode = -1
		out.Error = "agent filesystem root is unavailable"
		return out
	}
	maxBytes := int64(8 << 20)
	if c.Kind == "fs_upload" {
		maxBytes = maxAgentUploadBytes
	} else if c.Kind == "fs_download" {
		maxBytes = maxAgentDownloadBytes
	}
	if p.MaxBytes <= 0 || p.MaxBytes > maxBytes {
		p.MaxBytes = maxBytes
	}
	var value any
	switch c.Kind {
	case "fs_list":
		value, err = agentfs.List(root, p.Path)
	case "fs_read", "fs_download":
		var data []byte
		var sum string
		data, sum, err = agentfs.Read(root, p.Path, p.MaxBytes)
		if err == nil {
			value = map[string]string{"content_base64": base64.StdEncoding.EncodeToString(data), "sha256": sum}
		}
	case "fs_write", "fs_upload":
		var data []byte
		data, err = base64.StdEncoding.DecodeString(p.ContentBase64)
		if err == nil {
			var sum, backup string
			sum, backup, err = agentfs.Write(root, p.Path, p.ExpectedSHA256, data, p.MaxBytes)
			if err == nil {
				value = map[string]string{"sha256": sum, "backup_path": backup}
			}
		}
	case "fs_mkdir":
		err = agentfs.Mkdir(root, p.Path)
	case "fs_delete":
		err = agentfs.Delete(root, p.Path)
	case "fs_rename":
		err = agentfs.Rename(root, p.Path, p.To)
	default:
		err = fmt.Errorf("unsupported agent task %q", c.Kind)
	}
	if err != nil {
		out.ExitCode = -1
		out.Error = err.Error()
		return out
	}
	if value != nil {
		b, e := json.Marshal(value)
		if e != nil {
			out.ExitCode = -1
			out.Error = e.Error()
			return out
		}
		out.Output = string(b)
	}
	return out
}

type terminalOpenPayload struct {
	SessionID string `json:"session_id"`
	Cols      int    `json:"cols"`
	Rows      int    `json:"rows"`
}
type terminalNext struct {
	State  string `json:"state"`
	Cols   int    `json:"cols"`
	Rows   int    `json:"rows"`
	Events []struct {
		ID   int64  `json:"id"`
		Data string `json:"data"`
	} `json:"events"`
}

func startAgentTerminal(cfg config, c command) result {
	out := result{ID: c.ID, ExitCode: 0}
	var p terminalOpenPayload
	if err := json.Unmarshal(c.Payload, &p); err != nil || p.SessionID == "" {
		out.ExitCode = -1
		out.Error = "invalid terminal session payload"
		return out
	}
	if _, loaded := activeAgentTerminals.LoadOrStore(p.SessionID, true); loaded {
		out.ExitCode = -1
		out.Error = "terminal session already exists"
		return out
	}
	if p.Cols < 20 || p.Cols > 400 {
		p.Cols = 120
	}
	if p.Rows < 5 || p.Rows > 200 {
		p.Rows = 36
	}
	cmd := exec.Command("/bin/sh", "-l")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(p.Cols), Rows: uint16(p.Rows)})
	if err != nil {
		activeAgentTerminals.Delete(p.SessionID)
		out.ExitCode = -1
		out.Error = "could not start interactive shell: " + err.Error()
		return out
	}
	resp, err := request(http.MethodPost, cfg.ServerURL+"/agent/v1/terminal/"+p.SessionID+"/opened", cfg.DeviceToken, nil)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		if resp != nil {
			resp.Body.Close()
		}
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		activeAgentTerminals.Delete(p.SessionID)
		out.ExitCode = -1
		out.Error = "server rejected terminal session"
		return out
	}
	resp.Body.Close()
	go runAgentTerminal(cfg, p, cmd, ptmx)
	out.Output = "terminal session started"
	return out
}

func runAgentTerminal(cfg config, p terminalOpenPayload, shell *exec.Cmd, ptmx *os.File) {
	defer activeAgentTerminals.Delete(p.SessionID)
	defer ptmx.Close()
	finished := make(chan struct{})
	go func() {
		buf := make([]byte, 12<<10)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				data := base64.StdEncoding.EncodeToString(buf[:n])
				resp, e := request(http.MethodPost, cfg.ServerURL+"/agent/v1/terminal/"+p.SessionID+"/output", cfg.DeviceToken, map[string]string{"data": data})
				if e == nil {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}
			if err != nil {
				close(finished)
				return
			}
		}
	}()
	defer func() {
		if shell.Process != nil {
			_ = shell.Process.Kill()
			_ = shell.Wait()
		}
		resp, err := request(http.MethodPost, cfg.ServerURL+"/agent/v1/terminal/"+p.SessionID+"/closed", cfg.DeviceToken, nil)
		if err == nil {
			resp.Body.Close()
		}
	}()
	var cursor int64
	cols, rows := p.Cols, p.Rows
	for {
		select {
		case <-finished:
			return
		default:
		}
		resp, err := request(http.MethodGet, cfg.ServerURL+"/agent/v1/terminal/"+p.SessionID+"/next?cursor="+fmt.Sprint(cursor), cfg.DeviceToken, nil)
		if err != nil {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return
		}
		var next terminalNext
		err = json.NewDecoder(resp.Body).Decode(&next)
		resp.Body.Close()
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		for _, event := range next.Events {
			cursor = event.ID
			data, e := base64.StdEncoding.DecodeString(event.Data)
			if e == nil && len(data) > 0 {
				_, _ = ptmx.Write(data)
			}
		}
		if next.Cols >= 20 && next.Cols <= 400 && next.Rows >= 5 && next.Rows <= 200 && (next.Cols != cols || next.Rows != rows) {
			_ = pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(next.Cols), Rows: uint16(next.Rows)})
			cols, rows = next.Cols, next.Rows
		}
		if next.State == "closed" || next.State == "failed" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
