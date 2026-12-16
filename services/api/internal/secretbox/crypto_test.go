package secretbox

import (
	"encoding/base64"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	sealed, err := Encrypt(key, "sensitive credential")
	if err != nil {
		t.Fatal(err)
	}
	if sealed == "sensitive credential" || sealed == "" {
		t.Fatal("credential was not encrypted")
	}
	plain, err := Decrypt(key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "sensitive credential" {
		t.Fatalf("got %q", plain)
	}
}

func TestEncryptRejectsInvalidKey(t *testing.T) {
	if _, err := Encrypt([]byte("short"), "secret"); err == nil {
		t.Fatal("expected invalid key error")
	}
}

func TestDecryptRejectsTamperedCiphertext(t *testing.T) {
	key := make([]byte, 32)
	sealed, err := Encrypt(key, "private value")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xff
	if _, err := Decrypt(key, base64.RawStdEncoding.EncodeToString(raw)); err == nil {
		t.Fatal("expected tampered ciphertext to be rejected")
	}
}

func TestDecryptBytesReturnsCallerOwnedPlaintext(t *testing.T) {
	key := make([]byte, 32)
	sealed, err := Encrypt(key, "argv secret")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := DecryptBytes(key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "argv secret" {
		t.Fatalf("got %q", plain)
	}
	clear(plain)
	if string(plain) == "argv secret" {
		t.Fatal("plaintext buffer was not cleared")
	}
}
