package agentprotocol

import (
	"strings"
	"testing"
	"time"
)

func TestTokenHashDoesNotExposeToken(t *testing.T) {
	token := "mta_" + strings.Repeat("a", 48)
	got := TokenHash(token)
	if got == token || len(got) != 64 {
		t.Fatalf("expected a SHA-256 hex digest, got %q", got)
	}
	if got != TokenHash(token) {
		t.Fatal("token hash must be deterministic")
	}
}

func TestValidateCommandRejectsEmptyNULAndOversized(t *testing.T) {
	for _, command := range []string{"", "   ", "echo hi\x00bad", strings.Repeat("x", MaxCommandBytes+1)} {
		if err := ValidateCommand(command); err == nil {
			t.Fatalf("expected invalid command to be rejected: %q", command[:min(len(command), 24)])
		}
	}
	if err := ValidateCommand("printf 'hello\\n'"); err != nil {
		t.Fatalf("valid command rejected: %v", err)
	}
}

func TestClampTimeout(t *testing.T) {
	if got := ClampTimeout(0); got != 15*time.Second {
		t.Fatalf("default timeout = %s", got)
	}
	if got := ClampTimeout(120 * time.Second); got != MaxCommandTimeout {
		t.Fatalf("timeout not capped: %s", got)
	}
}
