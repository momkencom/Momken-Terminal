package client

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExecuteSendsLengthPrefixedEnvelopeAndReturnsOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	wantEnvelope := []byte(`{"signed":"opaque"}`)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		payload := make([]byte, binary.BigEndian.Uint32(header[:]))
		if _, err := io.ReadFull(conn, payload); err != nil {
			return
		}
		if string(payload) != string(wantEnvelope) {
			return
		}
		body, _ := json.Marshal(struct {
			Output []byte `json:"output,omitempty"`
		}{Output: []byte("ok")})
		binary.BigEndian.PutUint32(header[:], uint32(len(body)))
		_, _ = conn.Write(header[:])
		_, _ = conn.Write(body)
	}()
	got, err := Execute(context.Background(), path, wantEnvelope)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ok" {
		t.Fatalf("output = %q, want ok", got)
	}
}

func TestExecuteRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		envelope   []byte
	}{
		{name: "relative socket", path: "relative.sock", envelope: []byte("x")},
		{name: "empty envelope", path: "/tmp/broker.sock"},
		{name: "oversized envelope", path: "/tmp/broker.sock", envelope: make([]byte, (16<<10)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Execute(context.Background(), tc.path, tc.envelope); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestExecuteHonorsContextDeadline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			time.Sleep(200 * time.Millisecond)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := Execute(ctx, path, []byte("signed")); err == nil {
		t.Fatal("expected deadline error")
	}
}

func TestExecuteRejectsNonSocketPath(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-socket")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), file, []byte("signed")); err == nil {
		t.Fatal("expected dial error")
	}
}

func TestExecuteReturnsBrokerRejection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.sock")
	listener, err := net.Listen("unix", path)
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
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		size := binary.BigEndian.Uint32(header[:])
		if size == 0 || size > 16<<10 {
			return
		}
		if _, err := io.CopyN(io.Discard, conn, int64(size)); err != nil {
			return
		}
		body := []byte(`{"error":"owner approval is required"}`)
		binary.BigEndian.PutUint32(header[:], uint32(len(body)))
		_, _ = conn.Write(header[:])
		_, _ = conn.Write(body)
	}()
	_, err = Execute(context.Background(), path, []byte("signed-envelope"))
	if err == nil || err.Error() != "owner approval is required" {
		t.Fatalf("error = %v, want broker rejection", err)
	}
}

func TestExecuteRejectsMalformedBrokerResponse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.sock")
	listener, err := net.Listen("unix", path)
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
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		size := binary.BigEndian.Uint32(header[:])
		if _, err := io.CopyN(io.Discard, conn, int64(size)); err != nil {
			return
		}
		body := []byte(`{"output":"b2s="} {}`)
		binary.BigEndian.PutUint32(header[:], uint32(len(body)))
		_, _ = conn.Write(header[:])
		_, _ = conn.Write(body)
	}()
	if _, err := Execute(context.Background(), path, []byte("signed-envelope")); err == nil {
		t.Fatal("expected malformed response rejection")
	}
}

func TestExecuteStopsIOWhenContextIsCancelledWithoutDeadline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		close(accepted)
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		_, _ = io.CopyN(io.Discard, conn, int64(binary.BigEndian.Uint32(header[:])))
		var b [1]byte
		_, _ = conn.Read(b[:])
	}()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := Execute(ctx, path, []byte("signed-envelope")); done <- err }()
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("client did not connect")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected cancellation error")
		}
	case <-time.After(time.Second):
		t.Fatal("client I/O did not stop after cancellation")
	}
}
