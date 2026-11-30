package terminal

import "testing"

func TestValidateRemoteName(t *testing.T) {
	for _, name := range []string{"report.txt", "folder name", ".env"} {
		if err := ValidateRemoteName(name); err != nil {
			t.Errorf("valid name %q rejected: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "../escape", "a/b", `a\\b`, "bad\x00name"} {
		if err := ValidateRemoteName(name); err == nil {
			t.Errorf("unsafe name %q accepted", name)
		}
	}
}

func TestJoinRemotePathKeepsChildInsideParent(t *testing.T) {
	got, err := JoinRemotePath("/srv/data", "backup.tar")
	if err != nil || got != "/srv/data/backup.tar" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := JoinRemotePath("/srv/data", "../secrets"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestMaxRemoteDownloadSupportsFilesLargerThan25MiB(t *testing.T) {
	if MaxRemoteDownload < 100<<20 {
		t.Fatalf("remote download limit = %d bytes; want at least 100 MiB", MaxRemoteDownload)
	}
}
