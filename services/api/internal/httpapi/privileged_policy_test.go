package httpapi

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

func TestValidatePrivilegedPolicyUpdate(t *testing.T) {
	valid := privilegedPolicyInput{Enabled: true, ReadOnlyEnabled: true, AllowedOperations: []string{"systemd.unit.restart"}}
	if err := validatePrivilegedPolicyUpdate(valid); err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
	cases := []struct {
		name string
		in   privilegedPolicyInput
	}{
		{name: "unknown operation", in: privilegedPolicyInput{Enabled: true, AllowedOperations: []string{"shell.exec"}}},
		{name: "duplicate operation", in: privilegedPolicyInput{Enabled: true, AllowedOperations: []string{"systemd.unit.restart", "systemd.unit.restart"}}},
		{name: "whitespace operation", in: privilegedPolicyInput{Enabled: true, AllowedOperations: []string{" systemd.unit.restart"}}},
		{name: "mutating operation while disabled", in: privilegedPolicyInput{AllowedOperations: []string{"systemd.unit.restart"}}},
		{name: "read only while channel disabled", in: privilegedPolicyInput{ReadOnlyEnabled: true}},
		{name: "too many operations", in: privilegedPolicyInput{Enabled: true, AllowedOperations: []string{"systemd.unit.restart", "agent.config.update", "agent.status.inspect"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validatePrivilegedPolicyUpdate(tc.in); err == nil {
				t.Fatal("invalid policy unexpectedly accepted")
			}
		})
	}
}

func applyPrivilegedPolicyMigration(t *testing.T, dbPath string, dbExec interface {
	ExecContext(context.Context, string, ...any) (interface{ RowsAffected() (int64, error) }, error)
}) {
	t.Helper()
	// The concrete database migration is applied by the PostgreSQL fixture below.
	_ = dbPath
	_ = dbExec
}

func TestPrivilegedPolicyPostgresOwnerScopeAndVersioning(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	for _, name := range []string{"024_privileged_device_policy.sql", "026_privileged_signing_identity.sql"} {
		migration, err := os.ReadFile(filepath.Join("../../migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(context.Background(), string(migration)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/hosts/"+f.hostID+"/privileged-policy", nil)
	req.SetPathValue("id", f.hostID)
	req = req.WithContext(context.WithValue(req.Context(), webSessionUserIDContextKey{}, f.userID))
	response := httptest.NewRecorder()
	f.handler.getPrivilegedPolicy(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("get default policy status=%d body=%s", response.Code, response.Body.String())
	}
	var got privilegedPolicyResponse
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Enabled || got.ReadOnlyEnabled || got.PolicyVersion != 1 {
		t.Fatalf("unsafe default policy: %+v", got)
	}

	body, _ := json.Marshal(privilegedPolicyInput{Enabled: true, ReadOnlyEnabled: true, AllowedOperations: []string{"systemd.unit.restart"}})
	put := httptest.NewRequest(http.MethodPut, "/api/v1/hosts/"+f.hostID+"/privileged-policy", bytes.NewReader(body))
	put.SetPathValue("id", f.hostID)
	put = put.WithContext(context.WithValue(put.Context(), webSessionUserIDContextKey{}, f.userID))
	updated := httptest.NewRecorder()
	f.handler.putPrivilegedPolicy(updated, put)
	if updated.Code != http.StatusOK {
		t.Fatalf("update policy status=%d body=%s", updated.Code, updated.Body.String())
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || !got.ReadOnlyEnabled || got.PolicyVersion != 2 || len(got.AllowedOperations) != 1 {
		t.Fatalf("unexpected updated policy: %+v", got)
	}
	var auditCount int
	if err := f.db.QueryRow(`SELECT count(*) FROM audit_events WHERE user_id=$1 AND resource_id=$2 AND action='privileged.policy.updated'`, f.userID, f.hostID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("policy audit count=%d, want 1", auditCount)
	}

	other := "00000000-0000-0000-0000-000000000001"
	cross := httptest.NewRequest(http.MethodGet, "/api/v1/hosts/"+f.hostID+"/privileged-policy", nil)
	cross.SetPathValue("id", f.hostID)
	cross = cross.WithContext(context.WithValue(cross.Context(), webSessionUserIDContextKey{}, other))
	crossResponse := httptest.NewRecorder()
	f.handler.getPrivilegedPolicy(crossResponse, cross)
	if crossResponse.Code != http.StatusNotFound {
		t.Fatalf("cross-owner read status=%d, want 404 body=%s", crossResponse.Code, crossResponse.Body.String())
	}
}

func TestPrivilegedApprovalPostgresRequiresOwnerPolicyAndCreatesPendingBoundRequest(t *testing.T) {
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
	if _, err := f.db.Exec(`INSERT INTO privileged_device_policies(user_id,host_id,enabled,allowed_operations,policy_version) VALUES($1,$2,TRUE,ARRAY['systemd.unit.restart']::text[],11)`, f.userID, f.hostID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, f.auth.tokenID, f.hostID); err != nil {
		t.Fatal(err)
	}
	arguments := json.RawMessage(`{"unit":"momken-terminal-agent.service"}`)
	body, _ := json.Marshal(privilegedApprovalCreateInput{ActorID: f.auth.tokenID, Operation: "systemd.unit.restart", Arguments: arguments})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hosts/"+f.hostID+"/privileged-approvals", bytes.NewReader(body))
	req.SetPathValue("id", f.hostID)
	req = req.WithContext(context.WithValue(req.Context(), webSessionUserIDContextKey{}, f.userID))
	response := httptest.NewRecorder()
	f.handler.createPrivilegedApproval(response, req)
	if response.Code != http.StatusCreated {
		t.Fatalf("create privileged approval status=%d body=%s", response.Code, response.Body.String())
	}
	var created privilegedApprovalCreateResponse
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != "pending" || created.PolicyVersion != 11 || created.ActorID != f.auth.tokenID {
		t.Fatalf("approval was not correctly bound or was pre-approved: %+v", created)
	}
	var status, operation string
	var storedDigest []byte
	var storedVersion int64
	if err := f.db.QueryRow(`SELECT status,privileged_operation,privileged_arguments_sha256,privileged_policy_version FROM mcp_approvals WHERE id=$1`, created.ID).Scan(&status, &operation, &storedDigest, &storedVersion); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || operation != created.Operation || hex.EncodeToString(storedDigest) != created.ArgumentsHash || storedVersion != 11 {
		t.Fatalf("stored approval binding mismatch: status=%s operation=%s digest=%x version=%d", status, operation, storedDigest, storedVersion)
	}
	if response := f.decide(t, created.ID, "approved"); response.Code != http.StatusOK {
		t.Fatalf("explicit owner approval status=%d body=%s", response.Code, response.Body.String())
	}
	verifier := privileged.SQLApprovalVerifier{DB: f.db}
	binding := privileged.ApprovalBinding{UserID: f.userID, DeviceID: f.hostID, ActorID: f.auth.tokenID, Operation: created.Operation, ArgumentsSHA256: created.ArgumentsHash, PolicyVersion: 11}
	if err := verifier.Consume(created.ID, binding); err != nil {
		t.Fatalf("consume explicitly approved privileged request: %v", err)
	}
}

func TestPrivilegedAuditPostgresIsOwnerScoped(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	migration, err := os.ReadFile(filepath.Join("../../migrations", "024_privileged_device_policy.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(context.Background(), string(migration)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'privileged.policy.updated','host',$2,'{"policy_version":2}'::jsonb)`, f.userID, f.hostID); err != nil {
		t.Fatal(err)
	}
	request := func(userID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/hosts/"+f.hostID+"/privileged-audit", nil)
		req.SetPathValue("id", f.hostID)
		req = req.WithContext(context.WithValue(req.Context(), webSessionUserIDContextKey{}, userID))
		response := httptest.NewRecorder()
		f.handler.listPrivilegedAudit(response, req)
		return response
	}
	owned := request(f.userID)
	if owned.Code != http.StatusOK || !bytes.Contains(owned.Body.Bytes(), []byte("privileged.policy.updated")) {
		t.Fatalf("owner audit read status=%d body=%s", owned.Code, owned.Body.String())
	}
	foreign := request("00000000-0000-0000-0000-000000000001")
	if foreign.Code != http.StatusNotFound {
		t.Fatalf("cross-owner audit read status=%d, want 404 body=%s", foreign.Code, foreign.Body.String())
	}
}
