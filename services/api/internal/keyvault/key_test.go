package keyvault

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestGenerateEd25519ReturnsOpenSSHKeyAndFingerprint(t *testing.T) {
	generated, err := Generate("momken-terminal")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(generated.PrivateKey, "-----BEGIN OPENSSH PRIVATE KEY-----") {
		t.Fatalf("unexpected private key encoding")
	}
	if !strings.HasPrefix(generated.PublicKey, "ssh-ed25519 ") {
		t.Fatalf("unexpected public key: %q", generated.PublicKey)
	}
	if !strings.HasPrefix(generated.Fingerprint, "SHA256:") {
		t.Fatalf("unexpected fingerprint: %q", generated.Fingerprint)
	}
	if generated.PrivateKey == generated.PublicKey {
		t.Fatal("private and public keys must differ")
	}
}

func TestImportPrivateKeyRejectsInvalidInput(t *testing.T) {
	if _, err := Import("not a key", "", "test"); err == nil {
		t.Fatal("expected invalid key to be rejected")
	}
}

func TestImportPrivateKeyPreservesFingerprint(t *testing.T) {
	generated, err := Generate("test")
	if err != nil {
		t.Fatal(err)
	}
	imported, err := Import(generated.PrivateKey, "", "imported")
	if err != nil {
		t.Fatal(err)
	}
	if imported.Fingerprint != generated.Fingerprint {
		t.Fatalf("fingerprint changed: %s != %s", imported.Fingerprint, generated.Fingerprint)
	}
	if _, err := ssh.ParsePrivateKey([]byte(imported.PrivateKey)); err != nil {
		t.Fatalf("imported key should be normalized for SSH use: %v", err)
	}
}

func TestImportUnlocksPassphraseProtectedKey(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(private, "protected", []byte("correct horse"))
	if err != nil {
		t.Fatal(err)
	}
	protected := string(pem.EncodeToMemory(block))
	if _, err := Import(protected, "wrong", "bad"); err == nil {
		t.Fatal("expected wrong passphrase to fail")
	}
	imported, err := Import(protected, "correct horse", "unlocked")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ssh.ParsePrivateKey([]byte(imported.PrivateKey)); err != nil {
		t.Fatalf("unlocked key should be usable without passphrase: %v", err)
	}
}
