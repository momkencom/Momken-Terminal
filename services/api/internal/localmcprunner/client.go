package localmcprunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

type Request struct {
	ID               string            `json:"id"`
	Command          string            `json:"command"`
	Args             []string          `json:"args,omitempty"`
	WorkingDirectory string            `json:"working_directory,omitempty"`
	Environment      map[string]string `json:"environment,omitempty"`
	Operation        string            `json:"operation"`
	ToolName         string            `json:"tool_name,omitempty"`
	Arguments        map[string]any    `json:"arguments,omitempty"`
	TimeoutSeconds   int               `json:"timeout_seconds"`
}

type Response struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func Call(ctx context.Context, socket string, req Request) (json.RawMessage, error) {
	if strings.TrimSpace(socket) == "" {
		return nil, errors.New("terminal-host MCP runner socket is not configured")
	}
	if !strings.HasPrefix(socket, "/") || strings.ContainsRune(socket, 0) {
		return nil, errors.New("invalid terminal-host MCP runner socket path")
	}
	if req.ID == "" {
		return nil, errors.New("runner request id is required")
	}
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, fmt.Errorf("terminal-host MCP runner unavailable: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(35 * time.Second)
	if value, ok := ctx.Deadline(); ok && value.Before(deadline) {
		deadline = value
	}
	_ = conn.SetDeadline(deadline)
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, errors.New("could not send request to terminal-host MCP runner")
	}
	if unixConn, ok := conn.(*net.UnixConn); ok {
		if err := unixConn.CloseWrite(); err != nil {
			return nil, errors.New("could not finish terminal-host MCP runner request")
		}
	}
	var response Response
	decoder := json.NewDecoder(io.LimitReader(conn, maxResponseBytes+1))
	if err := decoder.Decode(&response); err != nil {
		return nil, errors.New("terminal-host MCP runner returned an invalid response")
	}
	if response.ID != req.ID {
		return nil, errors.New("terminal-host MCP runner response ID mismatch")
	}
	if response.Error != "" {
		return nil, errors.New(response.Error)
	}
	if len(response.Result) == 0 || len(response.Result) > maxResponseBytes {
		return nil, errors.New("terminal-host MCP runner response is empty or too large")
	}
	return response.Result, nil
}
