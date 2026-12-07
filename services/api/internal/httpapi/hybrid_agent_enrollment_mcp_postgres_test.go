package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPEnrollmentAndRevokeKeepOneHybridDeviceIdentity(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	key := bytes.Repeat([]byte{0x42}, 32)
	credential, err := secretbox.Encrypt(key, "test-password")
	if err != nil {
		t.Fatal(err)
	}
	f.handler.encryptionKey = key
	if _, err := f.db.ExecContext(context.Background(), "UPDATE hosts SET credential_ciphertext=$1 WHERE id=$2", credential, f.hostID); err != nil {
		t.Fatal(err)
	}
	f.handler.mcpPublicOrigin = "https://dev.terminal.momken.com"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "hybrid-enrollment-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	created, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "agent_enrollment_create", Arguments: map[string]any{"host_id": f.hostID}})
	if err != nil || created == nil || created.IsError {
		t.Fatalf("agent_enrollment_create result=%#v err=%v", created, err)
	}
	encoded, _ := json.Marshal(created.StructuredContent)
	var enrollment map[string]any
	if err := json.Unmarshal(encoded, &enrollment); err != nil {
		t.Fatal(err)
	}
	code, _ := enrollment["code"].(string)
	returnedHostID, _ := enrollment["host_id"].(string)
	if code == "" || returnedHostID != f.hostID {
		t.Fatalf("enrollment did not link to the existing SSH identity: %s", encoded)
	}

	body, _ := json.Marshal(agentEnrollInput{Code: code, Version: "integration-test"})
	req := httptest.NewRequest(http.MethodPost, "/agent/v1/enroll", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	f.handler.enrollAgent(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("Agent enrollment status=%d body=%s", rec.Code, rec.Body.String())
	}
	var enrolled map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &enrolled); err != nil {
		t.Fatal(err)
	}
	deviceID, _ := enrolled["device_id"].(string)
	deviceToken, _ := enrolled["device_token"].(string)
	if deviceID != f.hostID || deviceToken == "" {
		t.Fatalf("Agent enrollment created a separate device identity: %#v", enrolled)
	}

	var connectionType, authType string
	var tokenHash *string
	if err := f.db.QueryRowContext(ctx, "SELECT connection_type,auth_type,agent_token_hash FROM hosts WHERE id=$1 AND user_id=$2", f.hostID, f.userID).Scan(&connectionType, &authType, &tokenHash); err != nil {
		t.Fatal(err)
	}
	if connectionType != "hybrid" || authType != "password" || tokenHash == nil {
		t.Fatalf("enrollment did not produce one hybrid SSH+Agent identity: type=%s auth=%s token=%v", connectionType, authType, tokenHash)
	}

	revoked, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "agent_revoke", Arguments: map[string]any{"host_id": f.hostID}})
	if err != nil || revoked == nil || revoked.IsError {
		t.Fatalf("agent_revoke result=%#v err=%v", revoked, err)
	}
	if err := f.db.QueryRowContext(ctx, "SELECT connection_type,auth_type,agent_token_hash FROM hosts WHERE id=$1 AND user_id=$2", f.hostID, f.userID).Scan(&connectionType, &authType, &tokenHash); err != nil {
		t.Fatal(err)
	}
	if connectionType != "ssh" || authType != "password" || tokenHash != nil {
		t.Fatalf("revoking Agent deleted or damaged SSH identity: type=%s auth=%s token=%v", connectionType, authType, tokenHash)
	}
	var deviceCount int
	if err := f.db.QueryRowContext(ctx, "SELECT count(*) FROM hosts WHERE id=$1 AND user_id=$2", f.hostID, f.userID).Scan(&deviceCount); err != nil {
		t.Fatal(err)
	}
	if deviceCount != 1 {
		t.Fatalf("device count after Agent revoke=%d want 1", deviceCount)
	}
}
