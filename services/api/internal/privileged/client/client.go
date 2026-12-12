// Package client forwards opaque signed privileged envelopes to the local root broker.
// It deliberately has no signing, policy, command, or privilege-escalation capability.
package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

const (
	maxResponseBytes = 64 << 10
	ioTimeout        = 25 * time.Second
)

type brokerResponse struct {
	Output []byte `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Execute sends exactly one framed signed envelope to the configured Unix socket.
// The broker independently authenticates this process with SO_PEERCRED and verifies
// the signature, device binding, policy, replay nonce, and owner approval.
func Execute(ctx context.Context, socketPath string, envelope []byte) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("context is required")
	}
	if !filepath.IsAbs(socketPath) || socketPath == "/" {
		return nil, errors.New("broker socket path must be absolute")
	}
	if len(envelope) == 0 || len(envelope) > privileged.MaxEnvelopeBytes {
		return nil, errors.New("privileged envelope is empty or too large")
	}
	conn, err := (&net.Dialer{Timeout: ioTimeout}).DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("connect to privileged broker: %w", err)
	}
	defer conn.Close()
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	deadline := time.Now().Add(ioTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("set broker deadline: %w", err)
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(envelope)))
	if err := writeAll(conn, header[:]); err != nil {
		return nil, fmt.Errorf("write broker request frame: %w", err)
	}
	if err := writeAll(conn, envelope); err != nil {
		return nil, fmt.Errorf("write broker envelope: %w", err)
	}
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, fmt.Errorf("read broker response frame: %w", err)
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > maxResponseBytes {
		return nil, errors.New("broker response is empty or too large")
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(conn, body); err != nil {
		return nil, fmt.Errorf("read broker response: %w", err)
	}
	var response brokerResponse
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("decode broker response: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("broker response contains trailing JSON")
	}
	if response.Error != "" {
		return nil, errors.New(response.Error)
	}
	if response.Output == nil {
		return nil, errors.New("broker response omitted output")
	}
	return response.Output, nil
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
