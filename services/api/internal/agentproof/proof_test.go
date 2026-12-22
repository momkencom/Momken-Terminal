package agentproof

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

func testMessage(t *testing.T) (Message, ed25519.PrivateKey, ed25519.PublicKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyID, err := KeyID(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	nonce, err := GenerateNonce()
	if err != nil {
		t.Fatal(err)
	}
	return Message{
		Method: "POST", RequestURI: "/agent/v1/result?cursor=4",
		Body: []byte(`{"id":"task-1","output":"ok"}`),
		DeviceID: "device-1", KeyID: keyID,
		Timestamp: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC).Unix(),
		Nonce: nonce,
	}, privateKey, publicKey
}

func TestSignAndVerify(t *testing.T) {
	message, privateKey, publicKey := testMessage(t)
	proof, err := Sign(message, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(message, proof, publicKey, time.Unix(message.Timestamp, 0), time.Minute); err != nil {
		t.Fatalf("valid proof rejected: %v", err)
	}
}

func TestProofBindsEveryRequestField(t *testing.T) {
	message, privateKey, publicKey := testMessage(t)
	proof, err := Sign(message, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Message){
		"method": func(m *Message) { m.Method = "GET" },
		"request URI": func(m *Message) { m.RequestURI = "/agent/v1/result?cursor=5" },
		"body": func(m *Message) { m.Body = []byte(`{"id":"task-1","output":"tampered"}`) },
		"device": func(m *Message) { m.DeviceID = "device-2" },
		"key id": func(m *Message) { m.KeyID = "ed25519:other" },
		"timestamp": func(m *Message) { m.Timestamp++ },
		"nonce": func(m *Message) { m.Nonce = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, NonceBytes)) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			changed := message
			changed.Body = append([]byte(nil), message.Body...)
			mutate(&changed)
			if err := Verify(changed, proof, publicKey, time.Unix(message.Timestamp, 0), time.Minute); !errors.Is(err, ErrInvalidProof) {
				t.Fatalf("tampered %s accepted, error=%v", name, err)
			}
		})
	}
}

func TestVerifyRejectsExpiredProof(t *testing.T) {
	message, privateKey, publicKey := testMessage(t)
	proof, err := Sign(message, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	err = Verify(message, proof, publicKey, time.Unix(message.Timestamp+121, 0), 2*time.Minute)
	if !errors.Is(err, ErrExpiredProof) {
		t.Fatalf("expected expired proof, got %v", err)
	}
}

func TestSigningBytesUsesUnambiguousLengthPrefixes(t *testing.T) {
	base, _, _ := testMessage(t)
	a := base
	a.Method = "GET"
	a.RequestURI = "/a"
	b := base
	b.Method = "GE"
	b.RequestURI = "T/a"
	encodedA, err := SigningBytes(a)
	if err != nil {
		t.Fatal(err)
	}
	encodedB, err := SigningBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(encodedA, encodedB) {
		t.Fatal("different field boundaries produced identical signing bytes")
	}
}

func TestSigningBytesRejectsMalformedTargetAndNonce(t *testing.T) {
	message, _, _ := testMessage(t)
	cases := []Message{
		func() Message { m := message; m.RequestURI = "https://example.com/path"; return m }(),
		func() Message { m := message; m.RequestURI = "/path#fragment"; return m }(),
		func() Message { m := message; m.Nonce = "short"; return m }(),
		func() Message { m := message; m.Method = "post"; return m }(),
	}
	for _, tc := range cases {
		if _, err := SigningBytes(tc); !errors.Is(err, ErrInvalidProof) {
			t.Fatalf("malformed message accepted: %+v err=%v", tc, err)
		}
	}
}

func TestSignRejectsPrivateKeyAndKeyIDMismatch(t *testing.T) {
	message, privateKey, _ := testMessage(t)
	message.KeyID = "ed25519:wrong"
	if _, err := Sign(message, privateKey); !errors.Is(err, ErrInvalidProof) {
		t.Fatalf("key ID mismatch accepted: %v", err)
	}
	if _, err := Sign(message, []byte("short")); !errors.Is(err, ErrInvalidProof) {
		t.Fatalf("invalid private key accepted: %v", err)
	}
}
