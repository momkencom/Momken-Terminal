package terminal

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func testAuthorizedKey(t *testing.T) string {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
}

func TestAppendAuthorizedKeyAddsValidKeyOnce(t *testing.T) {
	key := testAuthorizedKey(t)
	updated, added, err := AppendAuthorizedKey("ssh-rsa AAAA existing\n", key)
	if err != nil {
		t.Fatal(err)
	}
	if !added {
		t.Fatal("expected new key to be added")
	}
	if strings.Count(string(updated), key) != 1 {
		t.Fatalf("expected exactly one copy of key, got %q", updated)
	}
	updatedAgain, addedAgain, err := AppendAuthorizedKey(string(updated), key)
	if err != nil {
		t.Fatal(err)
	}
	if addedAgain {
		t.Fatal("expected duplicate key not to be added")
	}
	if string(updatedAgain) != string(updated) {
		t.Fatal("duplicate operation changed authorized_keys")
	}
}

func TestAppendAuthorizedKeyRejectsMalformedKey(t *testing.T) {
	if _, _, err := AppendAuthorizedKey("", "not-an-ssh-key"); err == nil {
		t.Fatal("expected malformed key to be rejected")
	}
}
