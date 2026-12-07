package terminal

import (
	"context"
	"strings"
	"testing"
)

func TestStartRequiresKnownHostsFileBeforeConnecting(t *testing.T) {
	manager := NewManager(t.TempDir() + "/missing_known_hosts")
	_, err := manager.Start(context.Background(), "session-1", HostConfig{
		Hostname: "192.0.2.10", Port: 22, Username: "operator",
		AuthType: "password", Credential: "test",
	}, Dimensions{Cols: 80, Rows: 24})
	if err == nil || !strings.Contains(err.Error(), "host verification file is unavailable") {
		t.Fatalf("expected strict known_hosts guard, got %v", err)
	}
}

func TestWriteInputRejectsOversizedChunk(t *testing.T) {
	session := &Session{done: make(chan struct{})}
	err := session.WriteInput(make([]byte, 16*1024+1))
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected oversized input to be rejected, got %v", err)
	}
}

func TestReadOutputSinceUsesStableCursorAndBoundedBuffer(t *testing.T) {
	session := &Session{outputBuffer: []byte("0123456789"), outputOffset: 5, outputSequence: 15}
	got, cursor := session.ReadOutputSince(7, 4)
	if string(got) != "2345" || cursor != 11 {
		t.Fatalf("ReadOutputSince = %q, %d; want %q, 11", got, cursor, "2345")
	}
	got, cursor = session.ReadOutputSince(0, 3)
	if string(got) != "012" || cursor != 8 {
		t.Fatalf("expired cursor result = %q, %d; want %q, 8", got, cursor, "012")
	}
}
