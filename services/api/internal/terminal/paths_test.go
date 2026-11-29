package terminal

import "testing"

func TestNormalizeRemotePath(t *testing.T) {
	tests := []struct{ input, want string }{
		{"", "."}, {".", "."}, {"/var/www/../logs", "/var/logs"}, {"docs/./images", "docs/images"},
	}
	for _, tt := range tests {
		got, err := NormalizeRemotePath(tt.input)
		if err != nil || got != tt.want {
			t.Fatalf("NormalizeRemotePath(%q) = %q, %v; want %q", tt.input, got, err, tt.want)
		}
	}
}

func TestNormalizeRemotePathRejectsNUL(t *testing.T) {
	if _, err := NormalizeRemotePath("/tmp/a\x00b"); err == nil {
		t.Fatal("expected NUL path to be rejected")
	}
}
