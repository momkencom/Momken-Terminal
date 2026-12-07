package privileged

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type memoryNonces struct{ seen map[string]bool }
type approvalStub struct {
	want   ApprovalBinding
	called bool
	err    error
}

func (a *approvalStub) Consume(id string, binding ApprovalBinding) error {
	a.called = true
	if a.err != nil {
		return a.err
	}
	if id != "approval-1" || binding != a.want {
		return ErrApprovalInvalid
	}
	return nil
}

func (m *memoryNonces) Consume(_ context.Context, _ string, nonce string, expiresAt time.Time) error {
	if m.seen == nil {
		m.seen = map[string]bool{}
	}
	if m.seen[nonce] {
		return ErrReplay
	}
	m.seen[nonce] = true
	return nil
}

func signedRequest(t *testing.T, now time.Time, op string, args string, approval string) (Request, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := Request{KeyID: "test-key", UserID: "user-1", DeviceID: "device-1", DeviceKeyID: "device-key-1", ActorID: "actor-1", Operation: op, Arguments: json.RawMessage(args), ApprovalID: approval, PolicyVersion: 3, IssuedAt: now.Unix(), ExpiresAt: now.Add(30 * time.Second).Unix(), Nonce: "nonce-unique-123456", RequestID: "request-1"}
	if err := Sign(&r, priv); err != nil {
		t.Fatal(err)
	}
	return r, pub
}

func TestVerifyAcceptsValidSignedReadOnlyRequest(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	r, pub := signedRequest(t, now, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	nonces := &memoryNonces{}
	got, err := Verify(r, VerifyOptions{Now: now, PublicKeys: map[string]ed25519.PublicKey{"test-key": pub}, ExpectedUserID: "user-1", ExpectedDeviceID: "device-1", ExpectedDeviceKeyID: "device-key-1", ExpectedActorID: "actor-1", CurrentPolicyVersion: 3, Nonces: nonces})
	if err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	if got.Name != "agent.status.inspect" {
		t.Fatalf("unexpected operation: %s", got.Name)
	}
}

func TestVerifyRejectsTamperingAndWrongDevice(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	r, pub := signedRequest(t, now, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	opts := VerifyOptions{Now: now, PublicKeys: map[string]ed25519.PublicKey{"test-key": pub}, ExpectedUserID: "user-1", ExpectedDeviceID: "device-1", ExpectedDeviceKeyID: "device-key-1", ExpectedActorID: "actor-1", CurrentPolicyVersion: 3, Nonces: &memoryNonces{}}
	r.RequestID = "tampered-request"
	if _, err := Verify(r, opts); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("tampering error = %v", err)
	}
	r, pub = signedRequest(t, now, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	opts.PublicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	opts.ExpectedDeviceID = "other-device"
	if _, err := Verify(r, opts); !errors.Is(err, ErrTargetMismatch) {
		t.Fatalf("wrong target error = %v", err)
	}
}

func TestVerifyRejectsExpiredFuturePolicyAndReplay(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	r, pub := signedRequest(t, now.Add(-2*time.Minute), "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	opts := VerifyOptions{Now: now, PublicKeys: map[string]ed25519.PublicKey{"test-key": pub}, ExpectedUserID: "user-1", ExpectedDeviceID: "device-1", ExpectedDeviceKeyID: "device-key-1", ExpectedActorID: "actor-1", CurrentPolicyVersion: 3, Nonces: &memoryNonces{}}
	if _, err := Verify(r, opts); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired error = %v", err)
	}
	r, pub = signedRequest(t, now, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	opts.PublicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	opts.CurrentPolicyVersion = 4
	if _, err := Verify(r, opts); !errors.Is(err, ErrPolicyStale) {
		t.Fatalf("stale policy error = %v", err)
	}
	r, pub = signedRequest(t, now, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	opts.PublicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	opts.CurrentPolicyVersion = 3
	opts.Nonces = &memoryNonces{}
	if _, err := Verify(r, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(r, opts); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay error = %v", err)
	}
}

func TestVerifyRequiresApprovalForMutationsAndRejectsUnknownOperations(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	r, pub := signedRequest(t, now, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "")
	opts := VerifyOptions{Now: now, PublicKeys: map[string]ed25519.PublicKey{"test-key": pub}, ExpectedUserID: "user-1", ExpectedDeviceID: "device-1", ExpectedDeviceKeyID: "device-key-1", ExpectedActorID: "actor-1", CurrentPolicyVersion: 3, Nonces: &memoryNonces{}}
	if _, err := Verify(r, opts); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("approval error = %v", err)
	}
	r, pub = signedRequest(t, now, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "approval-1")
	opts.PublicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	if _, err := Verify(r, opts); !errors.Is(err, ErrApprovalInvalid) {
		t.Fatalf("missing approval verifier error = %v", err)
	}
	digest, err := ArgumentsDigest(r.Arguments)
	if err != nil {
		t.Fatal(err)
	}
	approval := &approvalStub{want: ApprovalBinding{UserID: "user-1", DeviceID: "device-1", ActorID: "actor-1", Operation: "systemd.unit.restart", ArgumentsSHA256: digest, PolicyVersion: 3}}
	opts.Approvals = approval
	if _, err := Verify(r, opts); err != nil {
		t.Fatalf("approved operation rejected: %v", err)
	}
	if !approval.called {
		t.Fatal("approval verifier was not called")
	}
	r, pub = signedRequest(t, now, "root.shell", `{"command":"id"}`, "approval-2")
	opts.PublicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	if _, err := Verify(r, opts); !errors.Is(err, ErrUnknownOperation) {
		t.Fatalf("unknown operation error = %v", err)
	}
}

func TestDecodeRejectsUnknownFieldsAndMalformedArguments(t *testing.T) {
	if _, err := Decode([]byte(`{"key_id":"k","unexpected":true}`)); err == nil {
		t.Fatal("unknown envelope field accepted")
	}
	if _, err := Decode([]byte(`{"key_id":"first","key_id":"second"}`)); err == nil {
		t.Fatal("duplicate envelope field accepted")
	}
	now := time.Now().UTC().Truncate(time.Second)
	r, pub := signedRequest(t, now, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "")
	r.Arguments = json.RawMessage(`{"unit":true}`)
	if err := Sign(&r, func() ed25519.PrivateKey { _, p, _ := ed25519.GenerateKey(rand.Reader); return p }()); err != nil {
		t.Fatal(err)
	}
	_ = pub
	if err := ValidateArguments(r.Operation, r.Arguments); err == nil {
		t.Fatal("invalid typed argument accepted")
	}
	if err := ValidateArguments("agent.status.inspect", json.RawMessage(`{"unit":"momken-terminal-agent.service","unit":"sshd.service"}`)); err == nil {
		t.Fatal("duplicate argument key accepted")
	}
	for _, origin := range []string{"https://", "https://user:pass@example.com", "http://example.com", "https://example.com/path"} {
		if err := ValidateArguments("agent.origin.validate", json.RawMessage(`{"origin":`+mustJSON(origin)+`}`)); err == nil {
			t.Fatalf("invalid origin accepted: %s", origin)
		}
	}
}

func mustJSON(v string) string { b, _ := json.Marshal(v); return string(b) }
