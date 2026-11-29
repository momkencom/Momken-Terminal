package keyvault

import (
	"strings"
	"testing"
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
}
