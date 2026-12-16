package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	localMCPMaxArgs        = 64
	localMCPMaxArgBytes    = 64 << 10
	localMCPMaxEnvEntries  = 64
	localMCPMaxEnvValue    = 16 << 10
	localMCPMaxFrameBytes  = 1 << 20
	localMCPMaxStderrBytes = 64 << 10
)

type localMCPTaskPayload struct {
	Command          string            `json:"command"`
	Args             []string          `json:"args"`
	WorkingDirectory string            `json:"working_directory,omitempty"`
	Environment      map[string]string `json:"environment,omitempty"`
	Operation        string            `json:"operation"`
	ToolName         string            `json:"tool_name,omitempty"`
	Arguments        map[string]any    `json:"arguments,omitempty"`
}

func validateLocalMCPTask(p localMCPTaskPayload) error {
	if !filepath.IsAbs(p.Command) || filepath.Clean(p.Command) != p.Command {
		return errors.New("local MCP command must be an absolute clean path")
	}
	switch strings.ToLower(filepath.Base(p.Command)) {
	case "sh", "bash", "dash", "zsh", "fish", "csh", "tcsh", "cmd.exe", "powershell.exe", "pwsh":
		return errors.New("shell executables are not allowed")
	}
	if len(p.Args) > localMCPMaxArgs {
		return errors.New("too many local MCP arguments")
	}
	for _, arg := range p.Args {
		if len(arg) > localMCPMaxArgBytes || strings.ContainsRune(arg, 0) {
			return errors.New("invalid local MCP argument")
		}
	}
	if p.WorkingDirectory != "" && (!filepath.IsAbs(p.WorkingDirectory) || filepath.Clean(p.WorkingDirectory) != p.WorkingDirectory) {
		return errors.New("working directory must be absolute and clean")
	}
	if len(p.Environment) > localMCPMaxEnvEntries {
		return errors.New("too many local MCP environment variables")
	}
	total := 0
	for key, value := range p.Environment {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.HasPrefix(key, "LD_") || strings.HasPrefix(key, "DYLD_") {
			return errors.New("invalid local MCP environment variable")
		}
		for _, ch := range key {
			if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '_') {
				return errors.New("invalid local MCP environment variable")
			}
		}
		if len(value) > localMCPMaxEnvValue || strings.ContainsRune(value, 0) {
			return errors.New("local MCP environment value exceeds limit")
		}
		total += len(key) + len(value)
	}
	if total > 256<<10 {
		return errors.New("local MCP environment exceeds limit")
	}
	switch p.Operation {
	case "tools/list":
	case "tools/call":
		if strings.TrimSpace(p.ToolName) == "" || len(p.ToolName) > 256 {
			return errors.New("tool_name is required")
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
	default:
		return errors.New("unsupported local MCP operation")
	}
	return nil
}

type localMCPStderr struct{ buffer bytes.Buffer }

func (w *localMCPStderr) Write(p []byte) (int, error) {
	remaining := localMCPMaxStderrBytes - w.buffer.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = w.buffer.Write(p[:remaining])
		} else {
			_, _ = w.buffer.Write(p)
		}
	}
	return len(p), nil
}

// validateLocalMCPRootPermissions checks the root and each ancestor so an
// untrusted local user cannot replace a path component between validation and use.
// A sticky, world-writable parent (for example /tmp) is allowed: the sticky bit
// prevents users from removing or renaming another user's child directory.
func validateLocalMCPRootPermissions(root string) error {
	uid := uint32(os.Geteuid())
	for current := root; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil || !info.IsDir() {
			return errors.New("local MCP allowlist path component is unavailable")
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || (stat.Uid != 0 && stat.Uid != uid) {
			return errors.New("local MCP allowlist path components must be owned by root or the Agent user")
		}
		writableByOthers := info.Mode().Perm() & 0022
		stickyParent := current != root && info.Mode()&os.ModeSticky != 0
		if writableByOthers != 0 && !stickyParent {
			return errors.New("local MCP allowlist path components must not be group- or world-writable")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return nil
}

func canonicalLocalMCPRoots(roots []string) ([]string, error) {
	if len(roots) == 0 {
		return nil, errors.New("local MCP allowlists are not configured")
	}
	canonical := make([]string, 0, len(roots))
	for _, root := range roots {
		if !filepath.IsAbs(root) || filepath.Clean(root) != root {
			return nil, errors.New("local MCP allowlist roots must be absolute clean paths")
		}
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			return nil, errors.New("local MCP allowlist root is unavailable")
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() || resolved == string(filepath.Separator) {
			return nil, errors.New("local MCP allowlist root must be a non-root directory")
		}
		if err := validateLocalMCPRootPermissions(resolved); err != nil {
			return nil, err
		}
		canonical = append(canonical, resolved)
	}
	return canonical, nil
}

func pathWithinLocalMCPRoots(path string, roots []string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

func validateLocalMCPFilePermissions(path string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("configured local MCP executable is not a regular file")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	uid := uint32(os.Geteuid())
	if !ok || (stat.Uid != 0 && stat.Uid != uid) || info.Mode().Perm()&0022 != 0 {
		return errors.New("local MCP executable must be owned by root or the Agent user and not group- or world-writable")
	}
	return nil
}

func resolveLocalMCPExecutable(path string, roots []string) (string, error) {
	canonicalRoots, err := canonicalLocalMCPRoots(roots)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", errors.New("configured local MCP executable is unavailable")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "", errors.New("configured local MCP executable is not a regular executable file")
	}
	if !pathWithinLocalMCPRoots(resolved, canonicalRoots) {
		return "", errors.New("local MCP executable is outside approved roots")
	}
	if err := validateLocalMCPRootPermissions(filepath.Dir(resolved)); err != nil {
		return "", err
	}
	if err := validateLocalMCPFilePermissions(resolved); err != nil {
		return "", err
	}
	switch strings.ToLower(filepath.Base(resolved)) {
	case "sh", "bash", "dash", "zsh", "fish", "csh", "tcsh", "cmd.exe", "powershell.exe", "pwsh":
		return "", errors.New("shell executables are not allowed")
	}
	return resolved, nil
}

func resolveLocalMCPWorkingDirectory(path string, roots []string) (string, error) {
	canonicalRoots, err := canonicalLocalMCPRoots(roots)
	if err != nil {
		return "", err
	}
	if path == "" {
		return canonicalRoots[0], nil
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", errors.New("configured local MCP working directory is unavailable")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("configured local MCP working directory is unavailable")
	}
	if !pathWithinLocalMCPRoots(resolved, canonicalRoots) {
		return "", errors.New("local MCP working directory is outside approved roots")
	}
	if err := validateLocalMCPRootPermissions(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func executeLocalMCPTask(parent context.Context, c command, p localMCPTaskPayload, cfg config) result {
	out := result{ID: c.ID, ExitCode: -1}
	if err := validateLocalMCPTask(p); err != nil {
		out.Error = err.Error()
		return out
	}
	seconds := c.TimeoutSeconds
	if seconds < 1 || seconds > 30 {
		seconds = 30
	}
	resolved, resolveErr := resolveLocalMCPExecutable(p.Command, cfg.LocalMCPExecutableRoots)
	if resolveErr != nil {
		out.Error = resolveErr.Error()
		return out
	}
	p.Command = resolved
	workingDirectory, cwdErr := resolveLocalMCPWorkingDirectory(p.WorkingDirectory, cfg.LocalMCPWorkingDirectoryRoots)
	if cwdErr != nil {
		out.Error = cwdErr.Error()
		return out
	}
	p.WorkingDirectory = workingDirectory
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	proc := exec.CommandContext(ctx, p.Command, p.Args...)
	proc.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	proc.Cancel = func() error {
		if proc.Process == nil {
			return nil
		}
		err := syscall.Kill(-proc.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	}
	proc.WaitDelay = time.Second
	proc.Dir = p.WorkingDirectory
	proc.Env = make([]string, 0, len(p.Environment))
	for key, value := range p.Environment {
		proc.Env = append(proc.Env, key+"="+value)
	}
	stdin, err := proc.StdinPipe()
	if err != nil {
		out.Error = "could not open local MCP stdin"
		return out
	}
	stdout, err := proc.StdoutPipe()
	if err != nil {
		out.Error = "could not open local MCP stdout"
		return out
	}
	stderr := &localMCPStderr{}
	proc.Stderr = stderr
	if err = proc.Start(); err != nil {
		out.Error = "could not start configured local MCP executable"
		return out
	}
	defer func() {
		if proc.Process != nil {
			_ = syscall.Kill(-proc.Process.Pid, syscall.SIGKILL)
		}
		_ = proc.Wait()
	}()
	writer := bufio.NewWriter(stdin)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), localMCPMaxFrameBytes)
	send := func(message map[string]any) error {
		b, e := json.Marshal(message)
		if e != nil {
			return e
		}
		if len(b) > localMCPMaxFrameBytes {
			return errors.New("MCP request exceeds frame limit")
		}
		if _, e = writer.Write(append(b, '\n')); e != nil {
			return e
		}
		return writer.Flush()
	}
	readResponse := func(id int) (json.RawMessage, error) {
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			if len(line) == 0 {
				continue
			}
			var envelope struct {
				JSONRPC string          `json:"jsonrpc"`
				ID      json.RawMessage `json:"id"`
				Result  json.RawMessage `json:"result"`
				Error   json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal(line, &envelope); err != nil {
				return nil, errors.New("local MCP server emitted invalid JSON-RPC")
			}
			if envelope.JSONRPC != "2.0" || len(envelope.ID) == 0 {
				continue
			}
			var got int
			if json.Unmarshal(envelope.ID, &got) != nil || got != id {
				continue
			}
			if len(envelope.Error) > 0 && string(envelope.Error) != "null" {
				return nil, fmt.Errorf("local MCP request failed: %s", envelope.Error)
			}
			if len(envelope.Result) == 0 {
				return nil, errors.New("local MCP response has no result")
			}
			return envelope.Result, nil
		}
		if err := scanner.Err(); err != nil {
			return nil, err
		}
		return nil, io.EOF
	}
	if err = send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "momken-terminal-agent", "version": version}}}); err != nil {
		out.Error = "could not initialize local MCP transport"
		return out
	}
	if _, err = readResponse(1); err != nil {
		out.Error = "local MCP initialization failed"
		return out
	}
	if err = send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}}); err != nil {
		out.Error = "could not complete local MCP initialization"
		return out
	}
	request := map[string]any{"jsonrpc": "2.0", "id": 2, "method": p.Operation, "params": map[string]any{}}
	if p.Operation == "tools/call" {
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		request["params"] = map[string]any{"name": p.ToolName, "arguments": p.Arguments}
	}
	if err = send(request); err != nil {
		out.Error = "could not send local MCP request"
		return out
	}
	response, err := readResponse(2)
	if err != nil {
		if ctx.Err() != nil {
			out.Error = "local MCP request timed out"
		} else {
			out.Error = "local MCP request failed: " + err.Error()
		}
		return out
	}
	_ = stdin.Close()
	out.ExitCode = 0
	out.Output = string(response)
	return out
}
