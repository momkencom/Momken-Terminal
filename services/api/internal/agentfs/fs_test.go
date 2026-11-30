package agentfs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveRejectsTraversalAndOutsideRoots(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := Resolve(root, "../escape", false); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := Resolve(root, filepath.Join(outside, "secret"), false); err == nil {
		t.Fatal("expected outside-root rejection")
	}
}

func TestResolveRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skip(err)
	}
	if _, err := Resolve(root, "escape/secret.txt", false); err == nil {
		t.Fatal("expected symlink escape rejection")
	}
}

func TestListAndWriteReadRoundTrip(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := List(root, ".")
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("unexpected listing: %#v, %v", entries, err)
	}
	content, sum, err := Read(root, "hello.txt", 1024)
	if err != nil || string(content) != "hello" || sum == "" {
		t.Fatalf("unexpected read: %q %q %v", content, sum, err)
	}
	newSum, backup, err := Write(root, "hello.txt", sum, []byte("updated"), 1024)
	if err != nil || newSum == sum || backup == "" {
		t.Fatalf("unexpected write: %q %q %v", newSum, backup, err)
	}
	content, _, err = Read(root, "hello.txt", 1024)
	if err != nil || string(content) != "updated" {
		t.Fatalf("unexpected updated content %q: %v", content, err)
	}
}

func TestDeleteRequiresEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "folder", "file"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Delete(root, "folder"); err == nil {
		t.Fatal("non-empty directory should not be deleted")
	}
}
