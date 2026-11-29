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
func (m *Manager) RunCommand(ctx context.Context, host HostConfig, command string, timeout time.Duration) (string, int, bool, error) {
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
