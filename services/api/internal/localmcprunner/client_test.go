package localmcprunner

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCallUsesUnixSocketAndReturnsStructuredResult(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "runner.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		raw, _ := io.ReadAll(conn)
		var req Request
		_ = json.Unmarshal(raw, &req)
		_ = json.NewEncoder(conn).Encode(Response{ID: req.ID, Result: json.RawMessage(`{"tools":[]}`)})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := Call(ctx, socket, Request{ID: "test-1", Command: "/usr/local/lib/momken-mcp/server", Operation: "tools/list", TimeoutSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"tools":[]}` {
		t.Fatalf("unexpected result: %s", got)
	}
}

func TestCallRejectsMissingSocketConfiguration(t *testing.T) {
	if _, err := Call(context.Background(), "", Request{}); err == nil {
		t.Fatal("expected empty socket path to fail closed")
	}
}

func TestCallRejectsResponseIDMismatch(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "runner.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = json.NewEncoder(conn).Encode(Response{ID: "other", Result: json.RawMessage(`{}`)})
	}()
	_, err = Call(context.Background(), socket, Request{ID: "expected", Command: "/usr/local/lib/momken-mcp/server", Operation: "tools/list", TimeoutSeconds: 5})
	if err == nil {
		t.Fatal("expected mismatched response id to fail")
	}
}

func TestCallDoesNotCreateSocketPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sock")
	_, _ = Call(context.Background(), path, Request{ID: "x"})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("client must never create runner socket")
	}
}
