package agentproof

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	ProtocolVersion  = "momken-agent-proof-v1"
	NonceBytes       = 24
	MaxRequestURI    = 8 << 10
	DefaultClockSkew = 2 * time.Minute
)

var (
	ErrInvalidProof = errors.New("invalid Agent proof-of-possession")
	ErrExpiredProof = errors.New("Agent proof timestamp is outside the allowed window")
)

type Proof struct {
	KeyID     string
	Timestamp int64
	Nonce     string
	Signature string
}

type Message struct {
	Method     string
	RequestURI string
	Body       []byte
	DeviceID   string
	KeyID      string
	Timestamp  int64
	Nonce      string
}

// KeyID is a stable, non-secret identifier derived from the Ed25519 public key.
func KeyID(publicKey ed25519.PublicKey) (string, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return "", ErrInvalidProof
	}
	sum := sha256.Sum256(publicKey)
	return "ed25519:" + hex.EncodeToString(sum[:]), nil
}

func GenerateNonce() (string, error) {
	nonce := make([]byte, NonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate Agent proof nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(nonce), nil
}

// SigningBytes encodes each field with a length prefix to avoid ambiguous
// concatenation. RequestURI is the exact escaped RequestURI received/sent,
// including its query string; callers must not parse and rebuild it.
func SigningBytes(message Message) ([]byte, error) {
	if err := validateMessage(message); err != nil {
		return nil, err
	}
	bodyHash := sha256.Sum256(message.Body)
	fields := [][]byte{
		[]byte(ProtocolVersion),
		[]byte(message.Method),
		[]byte(message.RequestURI),
		[]byte(message.DeviceID),
		[]byte(message.KeyID),
		int64Bytes(message.Timestamp),
		[]byte(message.Nonce),
		bodyHash[:],
	}
	return encodeFields(fields...), nil
}

func encodeFields(fields ...[]byte) []byte {
	size := 0
	for _, field := range fields {
		size += 4 + len(field)
	}
	encoded := make([]byte, 0, size)
	var length [4]byte
	for _, field := range fields {
		binary.BigEndian.PutUint32(length[:], uint32(len(field)))
		encoded = append(encoded, length[:]...)
		encoded = append(encoded, field...)
	}
	return encoded
}

func Sign(message Message, privateKey ed25519.PrivateKey) (Proof, error) {
	var proof Proof
	if len(privateKey) != ed25519.PrivateKeySize {
		return proof, ErrInvalidProof
	}
	publicKey := privateKey.Public().(ed25519.PublicKey)
	keyID, err := KeyID(publicKey)
	if err != nil {
		return proof, err
	}
	if message.KeyID == "" {
		message.KeyID = keyID
	}
	if message.KeyID != keyID {
		return proof, ErrInvalidProof
	}
	payload, err := SigningBytes(message)
	if err != nil {
		return proof, err
	}
	proof = Proof{
		KeyID:     keyID,
		Timestamp: message.Timestamp,
		Nonce:     message.Nonce,
		Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, payload)),
	}
	return proof, nil
}

func Verify(message Message, proof Proof, publicKey ed25519.PublicKey, now time.Time, maxClockSkew time.Duration) error {
	if len(publicKey) != ed25519.PublicKeySize || proof.KeyID == "" || proof.KeyID != message.KeyID ||
		proof.Timestamp != message.Timestamp || proof.Nonce != message.Nonce {
		return ErrInvalidProof
	}
	keyID, err := KeyID(publicKey)
	if err != nil || keyID != proof.KeyID {
		return ErrInvalidProof
	}
	if now.IsZero() {
		now = time.Now()
	}
	if maxClockSkew <= 0 {
		maxClockSkew = DefaultClockSkew
	}
	if message.Timestamp <= 0 || absDuration(now.Sub(time.Unix(message.Timestamp, 0))) > maxClockSkew {
		return ErrExpiredProof
	}
	payload, err := SigningBytes(message)
	if err != nil {
		return ErrInvalidProof
	}
	signature, err := base64.RawURLEncoding.DecodeString(proof.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize || !ed25519.Verify(publicKey, payload, signature) {
		return ErrInvalidProof
	}
	return nil
}

func validateMessage(message Message) error {
	if message.Method == "" || message.Method != strings.ToUpper(message.Method) ||
		message.RequestURI == "" || len(message.RequestURI) > MaxRequestURI ||
		!strings.HasPrefix(message.RequestURI, "/") || strings.ContainsAny(message.RequestURI, "\r\n#") ||
		message.DeviceID == "" || message.KeyID == "" || message.Timestamp <= 0 || !validNonce(message.Nonce) {
		return ErrInvalidProof
	}
	return nil
}

func validNonce(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(decoded) == NonceBytes
}

func int64Bytes(value int64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	return encoded[:]
}

func absDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}
