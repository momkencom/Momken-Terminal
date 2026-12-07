package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

func applyPrivilegedApprovalMigration(t *testing.T, dbExec *sql.DB) {
	t.Helper()
	migration, err := os.ReadFile(filepath.Join("../../migrations", "023_privileged_approval_binding.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbExec.ExecContext(context.Background(), string(migration)); err != nil {
		t.Fatalf("apply privileged approval migration: %v", err)
	}
}

func createPrivilegedApproval(t *testing.T, f *postgresApprovalFixture, policyVersion int64) (string, privileged.ApprovalBinding) {
	t.Helper()
	digest := sha256.Sum256([]byte(`{"unit":"momken-terminal-agent.service"}`))
	binding := privileged.ApprovalBinding{
		UserID: f.userID, DeviceID: f.hostID, ActorID: f.auth.tokenID,
		Operation: "systemd.unit.restart", ArgumentsSHA256: fmt.Sprintf("%x", digest), PolicyVersion: policyVersion,
	}
	var id string
	err := f.db.QueryRow(`INSERT INTO mcp_approvals(user_id,token_id,host_id,tool,payload_sha256,payload_summary,status,expires_at,privileged_operation,privileged_arguments_sha256,privileged_policy_version) VALUES($1,$2,$3,$4,$5,'{}'::jsonb,'approved',now()+interval '2 minutes',$4,$6,$7) RETURNING id::text`, f.userID, f.auth.tokenID, f.hostID, binding.Operation, make([]byte, 32), digest[:], policyVersion).Scan(&id)
	if err != nil {
		t.Fatalf("create privileged approval: %v", err)
	}
	return id, binding
}

func TestSQLApprovalVerifierBindsExactIdentityOperationArgumentsAndPolicy(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	applyPrivilegedApprovalMigration(t, f.db)
	id, binding := createPrivilegedApproval(t, f, 7)
	verifier := privileged.SQLApprovalVerifier{DB: f.db}

	wrong := binding
	wrong.PolicyVersion++
	if err := verifier.Consume(id, wrong); err == nil {
		t.Fatal("approval with a different policy version was consumed")
	}
	if err := verifier.Consume(id, binding); err != nil {
		t.Fatalf("consume exact approval: %v", err)
	}
	if err := verifier.Consume(id, binding); err == nil {
		t.Fatal("approval replay unexpectedly succeeded")
	}
}

func TestSQLApprovalVerifierRejectsCrossDeviceAndCrossActor(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	applyPrivilegedApprovalMigration(t, f.db)
	id, binding := createPrivilegedApproval(t, f, 3)
	verifier := privileged.SQLApprovalVerifier{DB: f.db}

	wrongDevice := binding
	wrongDevice.DeviceID = "00000000-0000-0000-0000-000000000001"
	if err := verifier.Consume(id, wrongDevice); err == nil {
		t.Fatal("approval for another device was consumed")
	}
	wrongActor := binding
	wrongActor.ActorID = "00000000-0000-0000-0000-000000000002"
	if err := verifier.Consume(id, wrongActor); err == nil {
		t.Fatal("approval for another actor was consumed")
	}
	var status string
	if err := f.db.QueryRow(`SELECT status FROM mcp_approvals WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "approved" {
		t.Fatalf("mismatched attempts changed approval status to %q", status)
	}
}

func TestPrivilegedEnvelopeSigningConsumesOnlyExactApprovedRequest(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	for _, name := range []string{"023_privileged_approval_binding.sql", "024_privileged_device_policy.sql", "026_privileged_signing_identity.sql"} {
		migration, err := os.ReadFile(filepath.Join("../../migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(context.Background(), string(migration)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	if _, err := f.db.Exec(`INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, f.auth.tokenID, f.hostID); err != nil {
		t.Fatal(err)
	}
	var deviceKeyID string
	if err := f.db.QueryRow(`INSERT INTO privileged_device_policies(user_id,host_id,enabled,read_only_enabled,allowed_operations,policy_version) VALUES($1,$2,TRUE,TRUE,ARRAY['systemd.unit.restart']::text[],9) RETURNING device_key_id`, f.userID, f.hostID).Scan(&deviceKeyID); err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f.handler.privilegedSigner, err = privileged.NewSigner("test-control-plane", private)
	if err != nil {
		t.Fatal(err)
	}
	arguments := json.RawMessage(`{"unit":"momken-terminal-agent.service"}`)
	digestHex, err := privileged.ArgumentsDigest(arguments)
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := hex.DecodeString(digestHex)
	var approvalID string
	if err := f.db.QueryRow(`INSERT INTO mcp_approvals(user_id,token_id,host_id,tool,payload_sha256,payload_summary,status,expires_at,privileged_operation,privileged_arguments_sha256,privileged_policy_version) VALUES($1,$2,$3,'systemd.unit.restart',$4,$5::jsonb,'pending',now()+interval '2 minutes','systemd.unit.restart',$6,9) RETURNING id::text`, f.userID, f.auth.tokenID, f.hostID, digest, string(arguments), digest).Scan(&approvalID); err != nil {
		t.Fatal(err)
	}
	if response := f.decide(t, approvalID, "approved"); response.Code != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", response.Code, response.Body.String())
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/hosts/"+f.hostID+"/privileged-approvals/"+approvalID+"/envelope", nil)
	request.SetPathValue("id", f.hostID)
	request.SetPathValue("approvalID", approvalID)
	request = request.WithContext(context.WithValue(request.Context(), webSessionUserIDContextKey{}, f.userID))
	response := httptest.NewRecorder()
	f.handler.issuePrivilegedEnvelope(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("issue envelope status=%d body=%s", response.Code, response.Body.String())
	}
	var result privilegedEnvelopeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	decoded, err := privileged.Decode(result.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.DeviceID != f.hostID || decoded.DeviceKeyID != deviceKeyID || decoded.ActorID != f.auth.tokenID || decoded.ApprovalID != approvalID || decoded.PolicyVersion != 9 {
		t.Fatalf("signed envelope is not bound to approved identity: %+v", decoded)
	}
	if _, err := privileged.Verify(decoded, privileged.VerifyOptions{Now: time.Now(), PublicKeys: map[string]ed25519.PublicKey{"test-control-plane": public}, ExpectedUserID: f.userID, ExpectedDeviceID: f.hostID, ExpectedDeviceKeyID: deviceKeyID, ExpectedActorID: f.auth.tokenID, CurrentPolicyVersion: 9, Nonces: allowTestNonce{}, Approvals: allowTestApproval{}}); err != nil {
		t.Fatalf("issued signature failed verification: %v", err)
	}
	var status string
	if err := f.db.QueryRow(`SELECT status FROM mcp_approvals WHERE id=$1`, approvalID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "consumed" {
		t.Fatalf("approval status=%s, want consumed", status)
	}
	second := httptest.NewRecorder()
	f.handler.issuePrivilegedEnvelope(second, request)
	if second.Code != http.StatusConflict {
		t.Fatalf("replayed issuance status=%d body=%s", second.Code, second.Body.String())
	}
}

type allowTestNonce struct{}

func (allowTestNonce) Consume(context.Context, string, string, time.Time) error { return nil }

type allowTestApproval struct{}

func (allowTestApproval) Consume(string, privileged.ApprovalBinding) error { return nil }
