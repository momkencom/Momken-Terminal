package terminal

import (
	"strings"
	"testing"
)

func TestCappedBufferLimitsConcurrentCommandOutput(t *testing.T) {
	var output cappedBuffer
	output.limit = 32
	if n, err := output.Write([]byte(strings.Repeat("x", 24))); n != 24 || err != nil {
		t.Fatalf("first write: %d %v", n, err)
	}
	if n, err := output.Write([]byte(strings.Repeat("y", 24))); n != 24 || err != nil {
		t.Fatalf("second write: %d %v", n, err)
	}
	got, truncated := output.result()
	if len(got) != 32 || !truncated || got != strings.Repeat("x", 24)+strings.Repeat("y", 8) {
		t.Fatalf("unexpected output length=%d truncated=%v", len(got), truncated)
	}
}

func TestRunCommandRejectsEmptyAndOversizedCommandsBeforeConnecting(t *testing.T) {
	manager := NewManager("")
	for _, command := range []string{"", "bad\x00command", strings.Repeat("x", MaxCommandLength+1)} {
		if _, _, _, err := manager.RunCommand(t.Context(), HostConfig{}, command, 0); err == nil {
			t.Errorf("expected invalid command to be rejected, length=%d", len(command))
		}
	}
}
