package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const MaxCommandLength = 16 << 10
const MaxCommandOutput = 64 << 10

// cappedBuffer bounds remote output while keeping stdout and stderr safe to write concurrently.
type cappedBuffer struct {
	mu        sync.Mutex
	data      bytes.Buffer
	limit     int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	remaining := b.limit - b.data.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.data.Write(p[:remaining])
			b.truncated = true
		} else {
			_, _ = b.data.Write(p)
		}
	} else if n > 0 {
		b.truncated = true
	}
	return n, nil
}
func (b *cappedBuffer) result() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String(), b.truncated
}

// RunCommand executes one non-interactive command on a pinned SSH host. It does not invoke a local shell.
func validateCommandEnvironment(environment map[string]string) error {
	if len(environment) > 64 {
		return errors.New("at most 64 environment variables are allowed")
	}
	total := 0
	for name, value := range environment {
		if name == "" || len(name) > 128 {
			return errors.New("invalid environment variable name")
		}
		for i, r := range name {
			valid := r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9'
			if !valid {
				return errors.New("invalid environment variable name")
			}
		}
		if strings.ContainsRune(value, '\x00') || len(value) > 64<<10 {
			return errors.New("environment variable value is invalid or exceeds 64 KiB")
		}
		total += len(name) + len(value)
		if total > 256<<10 {
			return errors.New("environment variables exceed 256 KiB")
		}
	}
	return nil
}

func (m *Manager) RunCommand(ctx context.Context, host HostConfig, command string, timeout time.Duration) (string, int, bool, error) {
	return m.RunCommandWithEnv(ctx, host, command, timeout, nil)
}

// RunCommandWithEnv sends environment values using SSH env requests, never by
// interpolating them into the remote command string or command-line arguments.
func (m *Manager) RunCommandWithEnv(ctx context.Context, host HostConfig, command string, timeout time.Duration, environment map[string]string) (string, int, bool, error) {
	if err := validateCommandEnvironment(environment); err != nil {
		return "", -1, false, err
	}
	command = strings.TrimSpace(command)
	if command == "" || len(command) > MaxCommandLength || strings.ContainsRune(command, '\x00') {
		return "", -1, false, errors.New("command is empty, contains a NUL byte, or exceeds the 16 KiB limit")
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, cleanup, err := m.openSSH(ctx, host)
	if err != nil {
		return "", -1, false, err
	}
	defer cleanup()
	session, err := client.NewSession()
	if err != nil {
		return "", -1, false, fmt.Errorf("could not create remote command session: %w", err)
	}
	defer session.Close()
	for name, value := range environment {
		if err := session.Setenv(name, value); err != nil {
			return "", -1, false, fmt.Errorf("remote SSH server rejected environment variable %q; configure AcceptEnv explicitly: %w", name, err)
		}
	}
	output := &cappedBuffer{limit: MaxCommandOutput}
	session.Stdout = output
	session.Stderr = output
	if err := session.Start(command); err != nil {
		return "", -1, false, fmt.Errorf("could not start remote command: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	select {
	case waitErr := <-done:
		text, truncated := output.result()
		exitCode := 0
		if waitErr != nil {
			var exitErr *ssh.ExitError
			if errors.As(waitErr, &exitErr) {
				exitCode = exitErr.ExitStatus()
			} else {
				return text, -1, truncated, waitErr
			}
		}
		return text, exitCode, truncated, nil
	case <-ctx.Done():
		_ = client.Close()
		<-done
		text, truncated := output.result()
		return text, -1, truncated, ctx.Err()
	}
}

var _ io.Writer = (*cappedBuffer)(nil)
