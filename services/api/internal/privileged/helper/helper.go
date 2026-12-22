package helper

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

var (
	ErrOperationDisabled = errors.New("privileged operation is disabled by local policy")
	ErrUnsafeFile        = errors.New("unsafe privileged helper file")
)

const (
	maxAgentConfigBytes = 64 << 10
	maxCommandOutput    = 32 << 10
)

type Config struct {
	KeyID             string   `json:"key_id"`
	PublicKey         []byte   `json:"public_key"`
	UserID            string   `json:"user_id"`
	DeviceID          string   `json:"device_id"`
	DeviceKeyID       string   `json:"device_key_id"`
	ActorID           string   `json:"actor_id"`
	PolicyVersion     int64    `json:"policy_version"`
	Enabled           bool     `json:"enabled"`
	ReadOnlyEnabled   bool     `json:"read_only_enabled"`
	AllowedOperations []string `json:"allowed_operations"`
	AgentConfigPath   string   `json:"agent_config_path"`
	StateDir          string   `json:"state_dir"`
}

func (c Config) Validate() error {
	if c.KeyID == "" || len(c.PublicKey) != ed25519.PublicKeySize || c.UserID == "" || c.DeviceID == "" || c.DeviceKeyID == "" || c.ActorID == "" || c.PolicyVersion <= 0 {
		return errors.New("privileged helper trust configuration is incomplete")
	}
	if !filepath.IsAbs(c.AgentConfigPath) || !filepath.IsAbs(c.StateDir) || c.AgentConfigPath == "/" || c.StateDir == "/" {
		return errors.New("privileged helper paths must be absolute and non-root")
	}
	seen := map[string]bool{}
	for _, operation := range c.AllowedOperations {
		if operation != "systemd.unit.restart" && operation != "agent.config.update" {
			return fmt.Errorf("operation %q is not supported by this helper", operation)
		}
		if seen[operation] {
			return errors.New("duplicate helper operation")
		}
		seen[operation] = true
	}
	if !c.Enabled && (c.ReadOnlyEnabled || len(c.AllowedOperations) != 0) {
		return errors.New("disabled helper cannot enable capabilities")
	}
	return nil
}

type Runner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type CommandRunner struct{}

func (CommandRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", "LC_ALL=C"}
	cmd.Stdin = nil
	var output boundedBuffer
	output.limit = maxCommandOutput
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if err != nil {
		return output.Bytes(), fmt.Errorf("allowlisted system command failed: %w", err)
	}
	return output.Bytes(), nil
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	original := len(p)
	remaining := b.limit - b.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.Buffer.Write(p)
	}
	return original, nil
}

type FileNonceStore struct{ Dir string }

func (s FileNonceStore) Consume(_ context.Context, deviceID, nonce string, expiresAt time.Time) error {
	if s.Dir == "" || deviceID == "" || nonce == "" || expiresAt.IsZero() {
		return privileged.ErrNonceStoreUnavailable
	}
	if err := secureStateDir(s.Dir); err != nil {
		return errors.Join(privileged.ErrNonceStoreUnavailable, err)
	}
	cleanupExpired(s.Dir, time.Now())
	key := sha256.Sum256([]byte(deviceID + "\x00" + nonce))
	path := filepath.Join(s.Dir, hex.EncodeToString(key[:]))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return privileged.ErrReplay
	}
	if err != nil {
		return errors.Join(privileged.ErrNonceStoreUnavailable, err)
	}
	_, writeErr := fmt.Fprintf(f, "%d\n", expiresAt.Unix())
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		_ = os.Remove(path)
		return errors.Join(privileged.ErrNonceStoreUnavailable, err)
	}
	return nil
}

func secureStateDir(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == string(filepath.Separator) {
		return ErrUnsafeFile
	}
	uid := uint32(os.Geteuid())
	checkChain := func() error {
		for current, isFinal := path, true; ; current, isFinal = filepath.Dir(current), false {
			info, err := os.Lstat(current)
			if err != nil {
				return err
			}
			stat, ok := info.Sys().(*syscall.Stat_t)
			if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return ErrUnsafeFile
			}
			if isFinal {
				if stat.Uid != uid || info.Mode().Perm()&0022 != 0 {
					return ErrUnsafeFile
				}
			} else {
				if stat.Uid != 0 && stat.Uid != uid {
					return ErrUnsafeFile
				}
				stickyWritableParent := info.Mode()&os.ModeSticky != 0
				if info.Mode().Perm()&0022 != 0 && !stickyWritableParent {
					return ErrUnsafeFile
				}
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
		}
		return nil
	}

	// Validate existing ancestors before creating anything: MkdirAll follows
	// symlinks, and the replay store must never be redirected through one.
	for current := path; ; current = filepath.Dir(current) {
		_, err := os.Lstat(current)
		if err == nil {
			if err := checkExistingStateAncestor(current, path, uid); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	if err := checkChain(); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm() != 0700 {
		if err := os.Chmod(path, 0700); err != nil {
			return err
		}
	}
	return nil
}

func checkExistingStateAncestor(current, target string, uid uint32) error {
	info, err := os.Lstat(current)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrUnsafeFile
	}
	if current == target {
		if stat.Uid != uid || info.Mode().Perm()&0022 != 0 {
			return ErrUnsafeFile
		}
		return nil
	}
	if stat.Uid != 0 && stat.Uid != uid {
		return ErrUnsafeFile
	}
	if info.Mode().Perm()&0022 != 0 && info.Mode()&os.ModeSticky == 0 {
		return ErrUnsafeFile
	}
	return nil
}

func cleanupExpired(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || len(entry.Name()) != 64 {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var expiry int64
		if _, err := fmt.Sscanf(string(b), "%d", &expiry); err == nil && expiry <= now.Unix() {
			_ = os.Remove(path)
		}
	}
}

// FileApprovalVerifier treats the signed envelope as the control plane's attestation
// that the exact approval was owner-approved and consumed server-side. It adds a
// second, durable one-use guard on this device; it does not replace server verification.
type FileApprovalVerifier struct {
	Store    FileNonceStore
	DeviceID string
}

func (v FileApprovalVerifier) Consume(approvalID string, _ privileged.ApprovalBinding) error {
	if strings.TrimSpace(approvalID) == "" {
		return privileged.ErrApprovalInvalid
	}
	return v.Store.Consume(context.Background(), v.DeviceID, "approval:"+approvalID, time.Now().Add(24*time.Hour))
}

func Execute(ctx context.Context, envelope []byte, cfg Config, runner Runner) ([]byte, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if runner == nil {
		runner = CommandRunner{}
	}
	req, err := privileged.Decode(envelope)
	if err != nil {
		return nil, err
	}
	readOnly := req.Operation == "agent.status.inspect" || req.Operation == "agent.origin.validate"
	if !cfg.Enabled || (readOnly && !cfg.ReadOnlyEnabled) || (!readOnly && !contains(cfg.AllowedOperations, req.Operation)) {
		return nil, ErrOperationDisabled
	}
	nonces := FileNonceStore{Dir: cfg.StateDir}
	verifyOptions := privileged.VerifyOptions{
		Context:              ctx,
		PublicKeys:           map[string]ed25519.PublicKey{cfg.KeyID: ed25519.PublicKey(cfg.PublicKey)},
		ExpectedUserID:       cfg.UserID,
		ExpectedDeviceID:     cfg.DeviceID,
		ExpectedDeviceKeyID:  cfg.DeviceKeyID,
		ExpectedActorID:      cfg.ActorID,
		CurrentPolicyVersion: cfg.PolicyVersion,
		Nonces:               nonces,
		Approvals:            FileApprovalVerifier{Store: nonces, DeviceID: cfg.DeviceID},
	}
	if _, err := privileged.Verify(req, verifyOptions); err != nil {
		return nil, err
	}
	switch req.Operation {
	case "agent.status.inspect":
		var args struct {
			Unit string `json:"unit"`
		}
		if err := json.Unmarshal(req.Arguments, &args); err != nil {
			return nil, privileged.ErrInvalidArguments
		}
		return runner.Run(ctx, "systemctl", "show", args.Unit, "--property=LoadState,ActiveState,SubState,MainPID,Result", "--no-pager")
	case "agent.origin.validate":
		var args struct {
			Origin string `json:"origin"`
		}
		if err := json.Unmarshal(req.Arguments, &args); err != nil {
			return nil, privileged.ErrInvalidArguments
		}
		u, _ := url.Parse(args.Origin)
		return json.Marshal(map[string]any{"valid": true, "scheme": u.Scheme, "host": u.Hostname()})
	case "systemd.unit.restart":
		var args struct {
			Unit string `json:"unit"`
		}
		if err := json.Unmarshal(req.Arguments, &args); err != nil {
			return nil, privileged.ErrInvalidArguments
		}
		return runner.Run(ctx, "systemctl", "restart", args.Unit)
	case "agent.config.update":
		var args struct {
			Field string `json:"field"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal(req.Arguments, &args); err != nil {
			return nil, privileged.ErrInvalidArguments
		}
		if err := atomicUpdateAgentConfig(cfg.AgentConfigPath, args.Field, args.Value); err != nil {
			return nil, err
		}
		return runner.Run(ctx, "systemctl", "restart", "momken-terminal-agent.service")
	default:
		return nil, privileged.ErrUnknownOperation
	}
}

func atomicUpdateAgentConfig(path, field, value string) error {
	if field != "server_url" && field != "api_url" {
		return privileged.ErrInvalidArguments
	}
	if err := privileged.ValidateArguments("agent.config.update", mustJSON(map[string]string{"field": field, "value": value})); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return errors.Join(ErrUnsafeFile, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > maxAgentConfigBytes || info.Mode().Perm()&0022 != 0 {
		return ErrUnsafeFile
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	openedInfo, statErr := f.Stat()
	if statErr != nil || !openedInfo.Mode().IsRegular() || openedInfo.Size() > maxAgentConfigBytes {
		_ = f.Close()
		return ErrUnsafeFile
	}
	original, readErr := io.ReadAll(io.LimitReader(f, maxAgentConfigBytes+1))
	closeErr := f.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	if len(original) > maxAgentConfigBytes {
		return ErrUnsafeFile
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal(original, &config); err != nil || config == nil {
		return ErrUnsafeFile
	}
	encoded, _ := json.Marshal(value)
	config[field] = encoded
	updated, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	updated = append(updated, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".momken-agent-config-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(info.Mode().Perm() & 0700); err != nil {
		tmp.Close()
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if err := tmp.Chown(int(stat.Uid), int(stat.Gid)); err != nil {
			tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(updated); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
func mustJSON(value any) []byte { b, _ := json.Marshal(value); return b }

func ReadEnvelope(r io.Reader) ([]byte, error) {
	limited := io.LimitReader(r, privileged.MaxEnvelopeBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > privileged.MaxEnvelopeBytes {
		return nil, errors.New("request envelope is empty or too large")
	}
	return data, nil
}

func LoadConfig(path string) (Config, error) {
	var cfg Config
	info, err := os.Lstat(path)
	if err != nil {
		return cfg, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0022 != 0 {
		return cfg, ErrUnsafeFile
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if len(b) > privileged.MaxEnvelopeBytes {
		return cfg, ErrUnsafeFile
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return cfg, errors.New("helper config contains trailing JSON")
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}
