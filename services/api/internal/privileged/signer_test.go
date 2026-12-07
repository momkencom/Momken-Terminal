package privileged

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSignerBuildsDeviceBoundShortLivedEnvelope(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSigner("control-dev-1", private)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	request, err := signer.NewRequest(RequestInput{
		UserID: "user-1", DeviceID: "device-1", DeviceKeyID: "device-key-1", ActorID: "actor-1",
		Operation: "systemd.unit.restart", Arguments: json.RawMessage(`{"unit":"momken-terminal-agent.service"}`),
		ApprovalID: "approval-1", PolicyVersion: 4, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if request.KeyID != "control-dev-1" || request.DeviceKeyID != "device-key-1" || request.ApprovalID != "approval-1" {
		t.Fatalf("unexpected envelope identity: %+v", request)
	}
	if request.ExpiresAt-request.IssuedAt > int64(90*time.Second/time.Second) {
		t.Fatalf("envelope TTL too long: %+v", request)
	}
	if _, err := Verify(request, VerifyOptions{Now: now, PublicKeys: map[string]ed25519.PublicKey{"control-dev-1": public}, ExpectedUserID: "user-1", ExpectedDeviceID: "device-1", ExpectedDeviceKeyID: "device-key-1", ExpectedActorID: "actor-1", CurrentPolicyVersion: 4, Nonces: allowNonce{}, Approvals: allowApproval{}}); err != nil {
		t.Fatalf("verify signer output: %v", err)
	}
}

func TestSignerRejectsInvalidInputAndNeverSignsReadOnlyOperations(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSigner("control-dev-1", private)
	if err != nil {
		t.Fatal(err)
	}
	_, err = signer.NewRequest(RequestInput{UserID: "u", DeviceID: "d", DeviceKeyID: "k", ActorID: "a", Operation: "agent.status.inspect", Arguments: json.RawMessage(`{"unit":"momken-terminal-agent.service"}`), PolicyVersion: 1})
	if err == nil {
		t.Fatal("read-only operation unexpectedly issued through owner approval signer")
	}
	_, err = signer.NewRequest(RequestInput{UserID: "u", DeviceID: "d", DeviceKeyID: "k", ActorID: "a", Operation: "systemd.unit.restart", Arguments: json.RawMessage(`{"unit":"sshd.service"}`), ApprovalID: "approval", PolicyVersion: 1})
	if err == nil {
		t.Fatal("invalid operation arguments unexpectedly signed")
	}
}

type allowNonce struct{}

func (allowNonce) Consume(_ context.Context, _, _ string, _ time.Time) error { return nil }

type allowApproval struct{}

func (allowApproval) Consume(string, ApprovalBinding) error { return nil }

func TestLoadPrivateKeyRequiresBase64Ed25519PrivateKey(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(private)
	loaded, err := LoadPrivateKey(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(loaded, private) {
		t.Fatal("loaded signing key differs from supplied key")
	}
	for _, invalid := range []string{"", "not-base64", base64.StdEncoding.EncodeToString([]byte("short")), " " + encoded} {
		if _, err := LoadPrivateKey(invalid); err == nil {
			t.Fatalf("invalid signing key accepted: %q", invalid)
		}
	}
}

func TestLoadPrivateKeyFileRequiresPrivateRegularOwnedFile(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "signing.key")
	encoded := []byte(base64.StdEncoding.EncodeToString(private))
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPrivateKeyFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(loaded, private) {
		t.Fatal("loaded key differs")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPrivateKeyFile(path); err == nil {
		t.Fatal("group/world-readable signing key accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "signing-link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPrivateKeyFile(link); err == nil {
		t.Fatal("symlink signing key accepted")
	}
	if _, err := LoadPrivateKeyFile(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing signing key accepted")
	}
}
