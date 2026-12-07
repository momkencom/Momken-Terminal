package privileged

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const IssuedEnvelopeTTL = 90 * time.Second

type RequestInput struct {
	UserID        string
	DeviceID      string
	DeviceKeyID   string
	ActorID       string
	Operation     string
	Arguments     json.RawMessage
	ApprovalID    string
	PolicyVersion int64
	Now           time.Time
}

type Signer struct {
	keyID      string
	privateKey ed25519.PrivateKey
}

func NewSigner(keyID string, privateKey ed25519.PrivateKey) (*Signer, error) {
	if strings.TrimSpace(keyID) == "" || len(keyID) > 128 || keyID != strings.TrimSpace(keyID) || len(privateKey) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid privileged signing key configuration")
	}
	return &Signer{keyID: keyID, privateKey: append(ed25519.PrivateKey(nil), privateKey...)}, nil
}

func (s *Signer) KeyID() string {
	if s == nil {
		return ""
	}
	return s.keyID
}
func (s *Signer) PublicKey() ed25519.PublicKey {
	if s == nil {
		return nil
	}
	return append(ed25519.PublicKey(nil), s.privateKey.Public().(ed25519.PublicKey)...)
}

func (s *Signer) NewRequest(input RequestInput) (Request, error) {
	var request Request
	if s == nil || len(s.privateKey) != ed25519.PrivateKeySize || input.UserID == "" || input.DeviceID == "" || input.DeviceKeyID == "" || input.ActorID == "" || input.ApprovalID == "" || input.PolicyVersion <= 0 {
		return request, errors.New("privileged signing input is incomplete")
	}
	op, ok := operations[input.Operation]
	if !ok || !op.Mutating {
		return request, ErrUnknownOperation
	}
	if err := ValidateArguments(input.Operation, input.Arguments); err != nil {
		return request, err
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	nonce, err := randomID(24)
	if err != nil {
		return request, err
	}
	requestID, err := randomID(18)
	if err != nil {
		return request, err
	}
	request = Request{KeyID: s.keyID, UserID: input.UserID, DeviceID: input.DeviceID, DeviceKeyID: input.DeviceKeyID, ActorID: input.ActorID, Operation: input.Operation, Arguments: append(json.RawMessage(nil), input.Arguments...), ApprovalID: input.ApprovalID, PolicyVersion: input.PolicyVersion, IssuedAt: now.Unix(), ExpiresAt: now.Add(IssuedEnvelopeTTL).Unix(), Nonce: nonce, RequestID: requestID}
	if err := Sign(&request, s.privateKey); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Signer) MarshalRequest(input RequestInput) ([]byte, Request, error) {
	request, err := s.NewRequest(input)
	if err != nil {
		return nil, Request{}, err
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, Request{}, err
	}
	return encoded, request, nil
}

func LoadPrivateKey(encoded string) (ed25519.PrivateKey, error) {
	if strings.TrimSpace(encoded) == "" || strings.TrimSpace(encoded) != encoded {
		return nil, errors.New("privileged signing key is not configured")
	}
	key, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		key, err = base64.StdEncoding.DecodeString(encoded)
	}
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("privileged signing key must be a base64 Ed25519 private key")
	}
	return ed25519.PrivateKey(key), nil
}

func randomID(size int) (string, error) {
	b := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// LoadPrivateKeyFile reads a base64 Ed25519 private key from a private file owned
// by the API process account. Symlinks, non-regular files, broad permissions and
// oversized files are rejected before reading any key material.
func LoadPrivateKeyFile(path string) (ed25519.PrivateKey, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("privileged signing key path must be absolute")
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 512 {
		return nil, errors.New("privileged signing key file must be a regular 0600 file")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("privileged signing key file must be owned by the API account")
	}
	data, err := io.ReadAll(io.LimitReader(f, 513))
	if err != nil {
		return nil, err
	}
	if len(data) > 512 {
		return nil, errors.New("privileged signing key file is too large")
	}
	return LoadPrivateKey(strings.TrimSpace(string(data)))
}
