package privileged

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

const (
	MaxEnvelopeBytes = 16 << 10
	MaxArgumentBytes = 4 << 10
	MaxRequestTTL    = 2 * time.Minute
	MaxClockSkew     = 30 * time.Second
)

var (
	ErrInvalidSignature      = errors.New("invalid privileged request signature")
	ErrTargetMismatch        = errors.New("privileged request target or actor mismatch")
	ErrExpired               = errors.New("privileged request expired or outside the allowed time window")
	ErrPolicyStale           = errors.New("privileged request policy version is stale")
	ErrReplay                = errors.New("privileged request nonce was already consumed")
	ErrApprovalRequired      = errors.New("owner approval is required for this operation")
	ErrApprovalInvalid       = errors.New("owner approval is missing, invalid, or not bound to this request")
	ErrUnknownOperation      = errors.New("privileged operation is not allowlisted")
	ErrInvalidArguments      = errors.New("invalid privileged operation arguments")
	ErrNonceStoreUnavailable = errors.New("privileged replay protection is unavailable")
)

type Request struct {
	KeyID         string          `json:"key_id"`
	UserID        string          `json:"user_id"`
	DeviceID      string          `json:"device_id"`
	DeviceKeyID   string          `json:"device_key_id"`
	ActorID       string          `json:"actor_id"`
	Operation     string          `json:"operation"`
	Arguments     json.RawMessage `json:"arguments"`
	ApprovalID    string          `json:"approval_id,omitempty"`
	PolicyVersion int64           `json:"policy_version"`
	IssuedAt      int64           `json:"issued_at"`
	ExpiresAt     int64           `json:"expires_at"`
	Nonce         string          `json:"nonce"`
	RequestID     string          `json:"request_id"`
	Signature     string          `json:"signature"`
}

type Operation struct {
	Name     string
	Mutating bool
}

var operations = map[string]Operation{
	"agent.status.inspect":  {Name: "agent.status.inspect"},
	"agent.origin.validate": {Name: "agent.origin.validate"},
	"systemd.unit.restart":  {Name: "systemd.unit.restart", Mutating: true},
	"agent.config.update":   {Name: "agent.config.update", Mutating: true},
}

type NonceStore interface {
	Consume(ctx context.Context, deviceID, nonce string, expiresAt time.Time) error
}

type ApprovalBinding struct {
	UserID          string
	DeviceID        string
	ActorID         string
	Operation       string
	ArgumentsSHA256 string
	PolicyVersion   int64
}

type ApprovalVerifier interface {
	Consume(approvalID string, binding ApprovalBinding) error
}

type VerifyOptions struct {
	Context              context.Context
	Now                  time.Time
	PublicKeys           map[string]ed25519.PublicKey
	ExpectedUserID       string
	ExpectedDeviceID     string
	ExpectedDeviceKeyID  string
	ExpectedActorID      string
	CurrentPolicyVersion int64
	Nonces               NonceStore
	Approvals            ApprovalVerifier
}

func signingBytes(r Request) ([]byte, error) {
	r.Signature = ""
	return json.Marshal(r)
}

func Sign(r *Request, privateKey ed25519.PrivateKey) error {
	if r == nil || len(privateKey) != ed25519.PrivateKeySize {
		return errors.New("invalid signing key or request")
	}
	payload, err := signingBytes(*r)
	if err != nil {
		return err
	}
	r.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, payload))
	return nil
}

func Decode(data []byte) (Request, error) {
	var r Request
	if len(data) == 0 || len(data) > MaxEnvelopeBytes {
		return r, errors.New("privileged envelope is empty or too large")
	}
	if err := rejectDuplicateJSONKeys(data); err != nil {
		return r, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, fmt.Errorf("invalid privileged envelope: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return r, errors.New("privileged envelope contains trailing JSON")
	}
	return r, nil
}

func Verify(r Request, opts VerifyOptions) (Operation, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if r.KeyID == "" || r.UserID == "" || r.DeviceID == "" || r.DeviceKeyID == "" || r.ActorID == "" || r.Operation == "" || r.Nonce == "" || r.RequestID == "" || r.PolicyVersion <= 0 {
		return Operation{}, errors.New("privileged request is missing required identity fields")
	}
	if r.UserID != opts.ExpectedUserID || r.DeviceID != opts.ExpectedDeviceID || r.DeviceKeyID != opts.ExpectedDeviceKeyID || r.ActorID != opts.ExpectedActorID {
		return Operation{}, ErrTargetMismatch
	}
	if r.PolicyVersion != opts.CurrentPolicyVersion {
		return Operation{}, ErrPolicyStale
	}
	issued := time.Unix(r.IssuedAt, 0)
	expires := time.Unix(r.ExpiresAt, 0)
	if r.IssuedAt <= 0 || r.ExpiresAt <= r.IssuedAt || issued.After(now.Add(MaxClockSkew)) || expires.Before(now) || expires.Sub(issued) > MaxRequestTTL {
		return Operation{}, ErrExpired
	}
	op, ok := operations[r.Operation]
	if !ok {
		return Operation{}, ErrUnknownOperation
	}
	if err := ValidateArguments(r.Operation, r.Arguments); err != nil {
		return Operation{}, err
	}
	if op.Mutating && strings.TrimSpace(r.ApprovalID) == "" {
		return Operation{}, ErrApprovalRequired
	}
	if op.Mutating && opts.Approvals == nil {
		return Operation{}, ErrApprovalInvalid
	}
	key := opts.PublicKeys[r.KeyID]
	if len(key) != ed25519.PublicKeySize {
		return Operation{}, ErrInvalidSignature
	}
	sig, err := base64.RawURLEncoding.DecodeString(r.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Operation{}, ErrInvalidSignature
	}
	payload, err := signingBytes(r)
	if err != nil || !ed25519.Verify(key, payload, sig) {
		return Operation{}, ErrInvalidSignature
	}
	if opts.Nonces == nil {
		return Operation{}, ErrNonceStoreUnavailable
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := opts.Nonces.Consume(ctx, r.DeviceID, r.Nonce, expires); err != nil {
		return Operation{}, err
	}
	if op.Mutating {
		digest, err := ArgumentsDigest(r.Arguments)
		if err != nil {
			return Operation{}, ErrInvalidArguments
		}
		binding := ApprovalBinding{UserID: r.UserID, DeviceID: r.DeviceID, ActorID: r.ActorID, Operation: r.Operation, ArgumentsSHA256: digest, PolicyVersion: r.PolicyVersion}
		if err := opts.Approvals.Consume(r.ApprovalID, binding); err != nil {
			return Operation{}, ErrApprovalInvalid
		}
	}
	return op, nil
}

func ArgumentsDigest(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || len(raw) > MaxArgumentBytes {
		return "", ErrInvalidArguments
	}
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		return "", ErrInvalidArguments
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		return "", ErrInvalidArguments
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return "", ErrInvalidArguments
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func ValidateArguments(operation string, raw json.RawMessage) error {
	if len(raw) == 0 || len(raw) > MaxArgumentBytes {
		return ErrInvalidArguments
	}
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		return ErrInvalidArguments
	}
	switch operation {
	case "agent.status.inspect", "systemd.unit.restart":
		var args struct {
			Unit string `json:"unit"`
		}
		if err := decodeStrict(raw, &args); err != nil || !allowedUnit(args.Unit) {
			return ErrInvalidArguments
		}
	case "agent.origin.validate":
		var args struct {
			Origin string `json:"origin"`
		}
		if err := decodeStrict(raw, &args); err != nil || !validOrigin(args.Origin) {
			return ErrInvalidArguments
		}
	case "agent.config.update":
		var args struct {
			Field string `json:"field"`
			Value string `json:"value"`
		}
		if err := decodeStrict(raw, &args); err != nil || (args.Field != "server_url" && args.Field != "api_url") || !validOrigin(args.Value) {
			return ErrInvalidArguments
		}
	default:
		return ErrUnknownOperation
	}
	return nil
}

func decodeStrict(raw []byte, target any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func allowedUnit(unit string) bool {
	switch unit {
	case "momken-terminal-agent.service":
		return true
	default:
		return false
	}
}

func validOrigin(value string) bool {
	if len(value) < 9 || len(value) > 256 || strings.TrimSpace(value) != value || strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Path == "" || u.Path == "/")
}

// rejectDuplicateJSONKeys rejects ambiguous JSON objects before normal decoding.
func rejectDuplicateJSONKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := consumeJSONValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}

func consumeJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]struct{}{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid JSON object key")
			}
			if _, exists := seen[key]; exists {
				return fmt.Errorf("duplicate JSON key %q", key)
			}
			seen[key] = struct{}{}
			if err := consumeJSONValue(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil || end != json.Delim('}') {
			return errors.New("invalid JSON object")
		}
	case '[':
		for dec.More() {
			if err := consumeJSONValue(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil || end != json.Delim(']') {
			return errors.New("invalid JSON array")
		}
	default:
		return errors.New("invalid JSON delimiter")
	}
	return nil
}
