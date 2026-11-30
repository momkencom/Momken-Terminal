package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"golang.org/x/crypto/ssh"
)

func TestTrustHostKeyRecordsTrustedStateAndAudit(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := terminal.HostKeyFingerprint(signer.PublicKey())
	body, err := json.Marshal(trustHostKeyInput{PublicKey: base64.StdEncoding.EncodeToString(signer.PublicKey().Marshal()), Fingerprint: fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/hosts/"+f.hostID+"/host-key/trust", strings.NewReader(string(body)))
	req.SetPathValue("id", f.hostID)
	response := httptest.NewRecorder()
	f.handler.trustHostKey(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("trust status = %d, body = %s", response.Code, response.Body.String())
	}
	var storedFingerprint string
	if err := f.db.QueryRow(`SELECT trusted_host_key_fingerprint FROM hosts WHERE id=$1`, f.hostID).Scan(&storedFingerprint); err != nil {
		t.Fatal(err)
	}
	if storedFingerprint != fingerprint {
		t.Fatalf("stored fingerprint = %q, want %q", storedFingerprint, fingerprint)
	}
	var historyCount, auditCount int
	if err := f.db.QueryRow(`SELECT count(*) FROM host_key_history WHERE host_id=$1 AND action='trusted'`, f.hostID).Scan(&historyCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT count(*) FROM audit_events WHERE resource_id=$1 AND action='ssh.host_key.trusted'`, f.hostID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if historyCount != 1 || auditCount != 1 {
		t.Fatalf("history/audit counts = %d/%d, want 1/1", historyCount, auditCount)
	}

	untrustRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/hosts/"+f.hostID+"/host-key", nil)
	untrustRequest.SetPathValue("id", f.hostID)
	untrustResponse := httptest.NewRecorder()
	f.handler.untrustHostKey(untrustResponse, untrustRequest)
	if untrustResponse.Code != http.StatusNoContent {
		t.Fatalf("untrust status = %d, body = %s", untrustResponse.Code, untrustResponse.Body.String())
	}
	if err := f.db.QueryRow(`SELECT count(*) FROM host_key_history WHERE host_id=$1 AND action='untrusted'`, f.hostID).Scan(&historyCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT count(*) FROM audit_events WHERE resource_id=$1 AND action='ssh.host_key.untrusted'`, f.hostID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if historyCount != 1 || auditCount != 1 {
		t.Fatalf("untrust history/audit counts = %d/%d, want 1/1", historyCount, auditCount)
	}
}
