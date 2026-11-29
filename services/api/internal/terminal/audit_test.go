package terminal

import "testing"

func TestInputAuditMetadataNeverIncludesTerminalContents(t *testing.T) {
	metadata := InputAuditMetadata([]byte("sudo password hunter2\n"))
	if metadata["input_bytes"] != 22 {
		t.Fatalf("expected byte count only, got %#v", metadata)
	}
	if len(metadata) != 1 {
		t.Fatalf("audit metadata must not contain input contents: %#v", metadata)
	}
}
