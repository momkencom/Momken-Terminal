//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	maxRunnerFrame      = 1 << 20
	maxRunnerArgs       = 64
	maxRunnerArgBytes   = 64 << 10
	maxRunnerEnvEntries = 64
	maxRunnerEnvValue   = 16 << 10
	maxRunnerOutput     = 1 << 20
)

var errUnsafeSocketPath = errors.New("unsafe runner socket path")

type runnerRequest struct {
	ID               string            `json:"id"`
	Command          string            `json:"command"`
	Args             []string          `json:"args,omitempty"`
	WorkingDirectory string            `json:"working_directory,omitempty"`
	Environment      map[string]string `json:"environment,omitempty"`
	Operation        string            `json:"operation"`
	ToolName         string            `json:"tool_name,omitempty"`
	Arguments        map[string]any    `json:"arguments,omitempty"`
	TimeoutSeconds   int               `json:"timeout_seconds,omitempty"`
}

type runnerResponse struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type runnerConfig struct {
	socket          string
	peerUID         uint
	socketGID       uint
	executableRoots []string
	workingRoots    []string
	concurrency     int
}

func main() {
	var cfg runnerConfig
	var execRoots, cwdRoots string
	flag.StringVar(&cfg.socket, "socket", "/run/momken-terminal/local-mcp.sock", "private Unix socket path")
	flag.UintVar(&cfg.peerUID, "peer-uid", 0, "only accept this connecting UID (required)")
	flag.UintVar(&cfg.socketGID, "socket-gid", 0, "group ID allowed to connect to the private socket (required)")
	flag.StringVar(&execRoots, "executable-roots", "/usr/local/lib/momken-mcp", "comma-separated executable allowlist roots")
	flag.StringVar(&cwdRoots, "working-roots", "/var/lib/momken-mcp", "comma-separated working-directory roots")
	flag.IntVar(&cfg.concurrency, "concurrency", 8, "maximum concurrent MCP child processes")
	flag.Parse()
	cfg.executableRoots = splitRoots(execRoots)
	cfg.workingRoots = splitRoots(cwdRoots)
	if err := validateRunnerConfig(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := serve(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateRunnerConfig(cfg runnerConfig) error {
	if cfg.peerUID == 0 {
		return errors.New("refusing to start without --peer-uid")
	}
	if cfg.socketGID == 0 {
		return errors.New("refusing to start without --socket-gid")
	}
	if cfg.concurrency < 1 || cfg.concurrency > 64 {
		return errors.New("concurrency must be between 1 and 64")
	}
	if len(cfg.executableRoots) == 0 {
		return errors.New("at least one executable root is required")
	}
	if len(cfg.workingRoots) == 0 {
		return errors.New("at least one working directory root is required")
	}
	return nil
}

func splitRoots(value string) []string {
	var roots []string
	for _, item := range strings.Split(value, ",") {
		item = filepath.Clean(strings.TrimSpace(item))
		if item != "." && filepath.IsAbs(item) {
			roots = append(roots, item)
		}
	}
	return roots
}

func validateSocketPath(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == string(filepath.Separator) {
		return errUnsafeSocketPath
	}
	if len(path) > 100 {
		return errUnsafeSocketPath
	}
	return nil
}

func validateRunnerRequest(req runnerRequest, executableRoots, workingRoots []string) error {
	if req.ID == "" || len(req.ID) > 128 {
		return errors.New("invalid request id")
	}
	if !filepath.IsAbs(req.Command) || filepath.Clean(req.Command) != req.Command || !withinAnyRoot(req.Command, executableRoots) {
		return errors.New("executable is outside approved roots")
	}
	switch strings.ToLower(filepath.Base(req.Command)) {
	case "sh", "bash", "dash", "zsh", "fish", "csh", "tcsh", "cmd.exe", "powershell.exe", "pwsh":
		return errors.New("shell executables are forbidden")
	}
	if len(req.Args) > maxRunnerArgs {
		return errors.New("too many arguments")
	}
	for _, arg := range req.Args {
		if len(arg) > maxRunnerArgBytes || strings.ContainsRune(arg, 0) {
			return errors.New("invalid argument")
		}
	}
	if req.WorkingDirectory != "" {
		if !filepath.IsAbs(req.WorkingDirectory) || filepath.Clean(req.WorkingDirectory) != req.WorkingDirectory || !withinAnyRoot(req.WorkingDirectory, workingRoots) {
			return errors.New("working directory is outside approved roots")
		}
	}
	if len(req.Environment) > maxRunnerEnvEntries {
		return errors.New("too many environment variables")
	}
	total := 0
	for key, value := range req.Environment {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.HasPrefix(key, "LD_") || strings.HasPrefix(key, "DYLD_") {
			return errors.New("unsafe environment variable")
		}
		for _, ch := range key {
			if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '_') {
				return errors.New("invalid environment variable name")
			}
		}
		if len(value) > maxRunnerEnvValue || strings.ContainsRune(value, 0) {
			return errors.New("environment value exceeds limit")
		}
		total += len(key) + len(value)
	}
	if total > 256<<10 {
		return errors.New("environment exceeds limit")
	}
	if req.Operation != "tools/list" && req.Operation != "tools/call" {
		return errors.New("unsupported MCP operation")
	}
	if req.Operation == "tools/call" && (strings.TrimSpace(req.ToolName) == "" || len(req.ToolName) > 256) {
		return errors.New("tool name is required")
	}
	if req.TimeoutSeconds < 1 || req.TimeoutSeconds > 30 {
		return errors.New("timeout must be between 1 and 30 seconds")
	}
	return nil
}

func withinAnyRoot(path string, roots []string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

func serve(cfg runnerConfig) error {
	if err := validateSocketPath(cfg.socket); err != nil {
		return err
	}
	if len(cfg.executableRoots) == 0 {
		return errors.New("at least one executable root is required")
	}
	if err := os.MkdirAll(filepath.Dir(cfg.socket), 0750); err != nil {
		return err
	}
	if info, err := os.Lstat(cfg.socket); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeSocket == 0 {
			return errors.New("refusing to replace non-socket path")
		}
		if err := os.Remove(cfg.socket); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	addr := &net.UnixAddr{Name: cfg.socket, Net: "unix"}
	listener, err := net.ListenUnix("unix", addr)
	if err != nil {
		return err
	}
	defer func() { listener.Close(); os.Remove(cfg.socket) }()
	if err := os.Chmod(cfg.socket, 0660); err != nil {
		return err
	}
	if err := os.Chown(cfg.socket, -1, int(cfg.socketGID)); err != nil {
		return fmt.Errorf("could not set runner socket group: %w", err)
	}
	var active sync.WaitGroup
	sem := make(chan struct{}, cfg.concurrency)
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			return err
		}
		sem <- struct{}{}
		active.Add(1)
		go func(c *net.UnixConn) {
			defer active.Done()
			defer func() { <-sem; c.Close() }()
			if err := authorizePeer(c, cfg.peerUID); err != nil {
				return
			}
			handleConnection(c, cfg)
		}(conn)
	}
}

func authorizePeer(conn *net.UnixConn, allowedUID uint) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var cred *syscall.Ucred
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		cred, sockErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return err
	}
	if sockErr != nil {
		return sockErr
	}
	if cred == nil || uint(cred.Uid) != allowedUID {
		return errors.New("unauthorized local MCP runner peer")
	}
	return nil
}

func handleConnection(conn net.Conn, cfg runnerConfig) {
	_ = conn.SetDeadline(time.Now().Add(35 * time.Second))
	raw, readErr := io.ReadAll(io.LimitReader(conn, maxRunnerFrame+1))
	if readErr != nil || len(raw) > maxRunnerFrame {
		_ = json.NewEncoder(conn).Encode(runnerResponse{Error: "runner request exceeds frame limit"})
		return
	}
	var req runnerRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		_ = json.NewEncoder(conn).Encode(runnerResponse{Error: "invalid runner request"})
		return
	}
	if err := validateRunnerRequest(req, cfg.executableRoots, cfg.workingRoots); err != nil {
		_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Error: err.Error()})
		return
	}
	resolved, err := filepath.EvalSymlinks(req.Command)
	if err != nil || !withinAnyRoot(resolved, cfg.executableRoots) {
		_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Error: "executable is unavailable or resolves outside approved roots"})
		return
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || !isELFExecutable(resolved) {
		_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Error: "executable must be a regular ELF binary"})
		return
	}
	req.Command = resolved
	if req.WorkingDirectory != "" {
		cwd, err := filepath.EvalSymlinks(req.WorkingDirectory)
		if err != nil || !withinAnyRoot(cwd, cfg.workingRoots) {
			_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Error: "working directory is unavailable"})
			return
		}
		req.WorkingDirectory = cwd
	}
	result, err := executeMCP(req)
	if err != nil {
		_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Error: err.Error()})
		return
	}
	if len(result) > maxRunnerOutput {
		_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Error: "MCP response exceeds limit"})
		return
	}
	_ = json.NewEncoder(conn).Encode(runnerResponse{ID: req.ID, Result: result})
}

func executeMCP(req runnerRequest) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(req.TimeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, req.Command, req.Args...)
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
	cmd.Dir = req.WorkingDirectory
	cmd.Env = make([]string, 0, len(req.Environment))
	for k, v := range req.Environment {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, errors.New("could not start approved MCP executable")
	}
	defer func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = cmd.Wait()
	}()
	writer := bufio.NewWriter(stdin)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), maxRunnerFrame)
	send := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if len(b) > maxRunnerFrame {
			return errors.New("MCP request exceeds frame limit")
		}
		if _, err = writer.Write(append(b, '\n')); err != nil {
			return err
		}
		return writer.Flush()
	}
	read := func(id int) (json.RawMessage, error) {
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			if len(line) == 0 {
				continue
			}
			var msg struct {
				JSONRPC string          `json:"jsonrpc"`
				ID      json.RawMessage `json:"id"`
				Result  json.RawMessage `json:"result"`
				Error   json.RawMessage `json:"error"`
			}
			if json.Unmarshal(line, &msg) != nil || msg.JSONRPC != "2.0" || len(msg.ID) == 0 {
				continue
			}
			var got int
			if json.Unmarshal(msg.ID, &got) != nil || got != id {
				continue
			}
			if len(msg.Error) > 0 && string(msg.Error) != "null" {
				return nil, errors.New("MCP backend returned an error")
			}
			if len(msg.Result) == 0 {
				return nil, errors.New("MCP backend returned an empty result")
			}
			return msg.Result, nil
		}
		if ctx.Err() != nil {
			return nil, errors.New("MCP backend timed out")
		}
		if err := scanner.Err(); err != nil {
			return nil, err
		}
		return nil, io.EOF
	}
	init := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "momken-terminal-host-runner", "version": "1"}}}
	if err := send(init); err != nil {
		return nil, err
	}
	if _, err := read(1); err != nil {
		return nil, errors.New("MCP backend initialization failed")
	}
	if err := send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}}); err != nil {
		return nil, err
	}
	params := map[string]any{}
	if req.Operation == "tools/call" {
		args := req.Arguments
		if args == nil {
			args = map[string]any{}
		}
		params = map[string]any{"name": req.ToolName, "arguments": args}
	}
	if err := send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": req.Operation, "params": params}); err != nil {
		return nil, err
	}
	result, err := read(2)
	_ = stdin.Close()
	return result, err
}

func isELFExecutable(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	magic := make([]byte, 4)
	if _, err := io.ReadFull(file, magic); err != nil {
		return false
	}
	return bytes.Equal(magic, []byte{0x7f, 'E', 'L', 'F'})
}
