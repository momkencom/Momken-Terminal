package helper

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

type fakeRunner struct {
	calls [][]string
	out   []byte
	err   error
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.out, f.err
}

func helperFixture(t *testing.T) (Config, ed25519.PrivateKey) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return Config{KeyID: "control-1", PublicKey: pub, UserID: "user-1", DeviceID: "device-1", DeviceKeyID: "device-key-1", ActorID: "actor-1", PolicyVersion: 7, Enabled: true, ReadOnlyEnabled: true, AllowedOperations: []string{"systemd.unit.restart", "agent.config.update"}, AgentConfigPath: filepath.Join(t.TempDir(), "agent.json"), StateDir: filepath.Join(t.TempDir(), "nonces")}, private
}

func signedEnvelope(t *testing.T, private ed25519.PrivateKey, operation, args, approval, nonce string) []byte {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	r := privileged.Request{KeyID: "control-1", UserID: "user-1", DeviceID: "device-1", DeviceKeyID: "device-key-1", ActorID: "actor-1", Operation: operation, Arguments: json.RawMessage(args), ApprovalID: approval, PolicyVersion: 7, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Minute).Unix(), Nonce: nonce, RequestID: "request-" + nonce}
	if err := privileged.Sign(&r, private); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestExecuteRejectsUntrustedOrDisabledOperations(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{}
	t.Run("invalid signature", func(t *testing.T) {
		b := signedEnvelope(t, private, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "", "nonce-invalid-signature")
		b[len(b)-3] ^= 1
		if _, err := Execute(context.Background(), b, cfg, runner); !errors.Is(err, privileged.ErrInvalidSignature) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("disabled channel", func(t *testing.T) {
		c := cfg
		c.Enabled = false
		c.ReadOnlyEnabled = false
		c.AllowedOperations = nil
		b := signedEnvelope(t, private, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "", "nonce-disabled-0001")
		if _, err := Execute(context.Background(), b, c, runner); !errors.Is(err, ErrOperationDisabled) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("read only disabled", func(t *testing.T) {
		c := cfg
		c.ReadOnlyEnabled = false
		b := signedEnvelope(t, private, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "", "nonce-readonly-disabled")
		if _, err := Execute(context.Background(), b, c, runner); !errors.Is(err, ErrOperationDisabled) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("unknown service", func(t *testing.T) {
		b := signedEnvelope(t, private, "systemd.unit.restart", `{"unit":"sshd.service"}`, "approval-1", "nonce-unknown-service")
		if _, err := Execute(context.Background(), b, cfg, runner); !errors.Is(err, privileged.ErrInvalidArguments) {
			t.Fatalf("error=%v", err)
		}
	})
	if len(runner.calls) != 0 {
		t.Fatalf("unsafe request executed: %#v", runner.calls)
	}
}

func TestExecuteReadOnlyStatusUsesFixedSystemctlArguments(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{out: []byte("ActiveState=active\nSubState=running\n")}
	b := signedEnvelope(t, private, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "", "nonce-status-000001")
	got, err := Execute(context.Background(), b, cfg, runner)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "active") {
		t.Fatalf("output=%s", got)
	}
	want := []string{"systemctl", "show", "momken-terminal-agent.service", "--property=LoadState,ActiveState,SubState,MainPID,Result", "--no-pager"}
	if len(runner.calls) != 1 || strings.Join(runner.calls[0], " ") != strings.Join(want, " ") {
		t.Fatalf("unexpected command: %#v", runner.calls)
	}
}

func TestExecuteMutationRequiresSignedApprovalAndRunsAllowlistedRestart(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{}
	b := signedEnvelope(t, private, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "approval-1", "nonce-restart-00001")
	if _, err := Execute(context.Background(), b, cfg, runner); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 || strings.Join(runner.calls[0], " ") != "systemctl restart momken-terminal-agent.service" {
		t.Fatalf("unexpected command: %#v", runner.calls)
	}
	if _, err := Execute(context.Background(), b, cfg, runner); !errors.Is(err, privileged.ErrReplay) {
		t.Fatalf("replay error=%v", err)
	}
}

func TestExecuteConfigUpdateIsAtomicAndPreservesOtherSecrets(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{}
	initial := []byte(`{"server_url":"https://old.example","device_id":"device-1","device_token":"keep-secret"}`)
	if err := os.WriteFile(cfg.AgentConfigPath, initial, 0600); err != nil {
		t.Fatal(err)
	}
	b := signedEnvelope(t, private, "agent.config.update", `{"field":"server_url","value":"https://dev.example"}`, "approval-config-1", "nonce-config-update1")
	if _, err := Execute(context.Background(), b, cfg, runner); err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(cfg.AgentConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(updated, &got); err != nil {
		t.Fatal(err)
	}
	if got["server_url"] != "https://dev.example" || got["device_token"] != "keep-secret" {
		t.Fatalf("config not safely updated: %s", updated)
	}
	if len(runner.calls) != 1 || runner.calls[0][0] != "systemctl" || runner.calls[0][1] != "restart" {
		t.Fatalf("agent restart not requested after config update: %#v", runner.calls)
	}
}

func TestFileNonceStorePersistsReplayProtectionAcrossInstances(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	now := time.Now().Add(time.Minute)
	first := FileNonceStore{Dir: dir}
	if err := first.Consume(context.Background(), "device-1", "nonce-1234567890123456", now); err != nil {
		t.Fatal(err)
	}
	second := FileNonceStore{Dir: dir}
	if err := second.Consume(context.Background(), "device-1", "nonce-1234567890123456", now); !errors.Is(err, privileged.ErrReplay) {
		t.Fatalf("second consume error=%v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("nonce entries=%d", len(entries))
	}
}

func TestConfigRejectsInsecureOrIncompleteTrustRoots(t *testing.T) {
	cfg, _ := helperFixture(t)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.PublicKey = nil
	if err := cfg.Validate(); err == nil {
		t.Fatal("missing key accepted")
	}
	cfg, _ = helperFixture(t)
	cfg.AgentConfigPath = "relative/agent.json"
	if err := cfg.Validate(); err == nil {
		t.Fatal("unsafe config path accepted")
	}
	_ = base64.RawURLEncoding
}

func TestApprovalIDCannotBeReusedWithAnotherSignedRequest(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{}
	first := signedEnvelope(t, private, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "approval-once-only", "nonce-approval-first-01")
	second := signedEnvelope(t, private, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "approval-once-only", "nonce-approval-second")
	if _, err := Execute(context.Background(), first, cfg, runner); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), second, cfg, runner); !errors.Is(err, privileged.ErrApprovalInvalid) {
		t.Fatalf("approval replay error=%v", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("approval replay executed: %#v", runner.calls)
	}
}

func TestFileNonceStoreConcurrentConsumeHasExactlyOneWinner(t *testing.T) {
	store := FileNonceStore{Dir: filepath.Join(t.TempDir(), "nonce-state")}
	const workers = 16
	start := make(chan struct{})
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			<-start
			results <- store.Consume(context.Background(), "device-1", "nonce-concurrent-123456", time.Now().Add(time.Minute))
		}()
	}
	close(start)
	winners := 0
	for i := 0; i < workers; i++ {
		if err := <-results; err == nil {
			winners++
		} else if !errors.Is(err, privileged.ErrReplay) {
			t.Fatalf("unexpected consume error: %v", err)
		}
	}
	if winners != 1 {
		t.Fatalf("successful nonce consumes=%d, want exactly 1", winners)
	}
}

func TestFileNonceStoreRejectsSymlinkStateDirectory(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := (FileNonceStore{Dir: link}).Consume(context.Background(), "device-1", "nonce-symlink-123456", time.Now().Add(time.Minute)); !errors.Is(err, privileged.ErrNonceStoreUnavailable) {
		t.Fatalf("symlink state directory error=%v", err)
	}
}

func TestAtomicConfigUpdateRejectsSymlinkAndMalformedFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte(`{"server_url":"https://old.example"}`), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "agent.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := atomicUpdateAgentConfig(link, "server_url", "https://new.example"); !errors.Is(err, ErrUnsafeFile) {
		t.Fatalf("symlink config error=%v", err)
	}
	if err := os.WriteFile(target, []byte(`{"server_url":"https://old.example"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := atomicUpdateAgentConfig(target, "server_url", "https://new.example"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("not-json"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := atomicUpdateAgentConfig(target, "server_url", "https://other.example"); !errors.Is(err, ErrUnsafeFile) {
		t.Fatalf("malformed config error=%v", err)
	}
}

func TestReadEnvelopeEnforcesMaximumSize(t *testing.T) {
	if _, err := ReadEnvelope(strings.NewReader(strings.Repeat("x", privileged.MaxEnvelopeBytes+1))); err == nil {
		t.Fatal("oversized envelope accepted")
	}
	if _, err := ReadEnvelope(strings.NewReader("")); err == nil {
		t.Fatal("empty envelope accepted")
	}
}

func TestExecuteRequiresEnabledOperationAndOwnerApproval(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{}
	cfg.AllowedOperations = nil
	b := signedEnvelope(t, private, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "approval-disabled-01", "nonce-policy-disabled-1")
	if _, err := Execute(context.Background(), b, cfg, runner); !errors.Is(err, ErrOperationDisabled) {
		t.Fatalf("disabled operation error=%v", err)
	}
	cfg, private = helperFixture(t)
	b = signedEnvelope(t, private, "systemd.unit.restart", `{"unit":"momken-terminal-agent.service"}`, "", "nonce-no-approval-0001")
	if _, err := Execute(context.Background(), b, cfg, runner); !errors.Is(err, privileged.ErrApprovalRequired) {
		t.Fatalf("missing approval error=%v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("unauthorized operation executed: %#v", runner.calls)
	}
}

func TestOriginValidationIsReadOnlyAndRejectsHTTP(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{}
	good := signedEnvelope(t, private, "agent.origin.validate", `{"origin":"https://dev.example"}`, "", "nonce-origin-good-0001")
	out, err := Execute(context.Background(), good, cfg, runner)
	if err != nil || !strings.Contains(string(out), `"valid":true`) {
		t.Fatalf("valid origin result=%s err=%v", out, err)
	}
	bad := signedEnvelope(t, private, "agent.origin.validate", `{"origin":"http://dev.example"}`, "", "nonce-origin-bad-00001")
	if _, err := Execute(context.Background(), bad, cfg, runner); !errors.Is(err, privileged.ErrInvalidArguments) {
		t.Fatalf("HTTP origin error=%v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("read-only origin validation invoked a command: %#v", runner.calls)
	}
}

func TestLoadConfigRejectsTrailingJSONAndUnknownFields(t *testing.T) {
	cfg, _ := helperFixture(t)
	cfgPath := filepath.Join(t.TempDir(), "helper.json")
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, append(encoded, []byte(` {"extra":true}`)...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(cfgPath); err == nil {
		t.Fatal("trailing JSON accepted")
	}
	if err := os.WriteFile(cfgPath, []byte(`{"unknown":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(cfgPath); err == nil {
		t.Fatal("unknown helper config field accepted")
	}
}


func TestFileNonceStoreRejectsForeignOwnedStateDirectory(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("ownership test requires root")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "foreign-state")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(dir, 65534, 65534); err != nil {
		t.Skipf("cannot assign foreign ownership: %v", err)
	}
	store := FileNonceStore{Dir: dir}
	if err := store.Consume(context.Background(), "device-1", "nonce-foreign-state-1234", time.Now().Add(time.Minute)); !errors.Is(err, privileged.ErrNonceStoreUnavailable) {
		t.Fatalf("foreign-owned state directory error=%v", err)
	}
}

func TestFileNonceStoreRejectsForeignOwnedParentDirectory(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("ownership test requires root")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "state")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(parent, 65534, 65534); err != nil {
		t.Skipf("cannot assign foreign ownership: %v", err)
	}
	store := FileNonceStore{Dir: dir}
	if err := store.Consume(context.Background(), "device-1", "nonce-foreign-parent-1234", time.Now().Add(time.Minute)); !errors.Is(err, privileged.ErrNonceStoreUnavailable) {
		t.Fatalf("foreign-owned parent directory error=%v", err)
	}
}
