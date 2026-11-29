package terminal

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func testHostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer.PublicKey()
}

func TestHostKeyFingerprintUsesOpenSSHSHA256Format(t *testing.T) {
	fingerprint := HostKeyFingerprint(testHostKey(t))
	if !strings.HasPrefix(fingerprint, "SHA256:") {
		t.Fatalf("unexpected fingerprint %q", fingerprint)
	}
}

func TestPinnedHostKeyRejectsUntrustedAndChangedKeys(t *testing.T) {
	if err := VerifyPinnedHostKey(nil, testHostKey(t)); err == nil {
		t.Fatal("untrusted key was accepted")
	}
	trusted := testHostKey(t)
	if err := VerifyPinnedHostKey(trusted.Marshal(), trusted); err != nil {
		t.Fatalf("trusted key rejected: %v", err)
	}
	if err := VerifyPinnedHostKey(trusted.Marshal(), testHostKey(t)); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("changed key was not rejected: %v", err)
	}
}
