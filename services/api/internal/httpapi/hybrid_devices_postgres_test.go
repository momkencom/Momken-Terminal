package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/agentprotocol"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func applyHybridDeviceMigration(t *testing.T, f *postgresApprovalFixture) {
	t.Helper()
	migration, err := os.ReadFile("../../migrations/021_hybrid_agent_ssh_devices.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(string(migration)); err != nil {
		t.Fatalf("apply hybrid device migration: %v", err)
	}
}

func TestAgentEnrollmentLinksToExistingSSHDeviceIdentity(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	applyHybridDeviceMigration(t, f)
	ctx := context.Background()
	var hostID string
	if err := f.db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,credential_ciphertext) VALUES($1,'linked-ssh','192.0.2.15',22,'operator','password',convert_to('encrypted-test','UTF8')) RETURNING id::text`, f.userID).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	code, err := randomAgentSecret("mtenroll_", 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO agent_enrollments(user_id,name,host_id,code_hash,expires_at) VALUES($1,'linked-ssh',$2,$3,now()+interval '10 minutes')`, f.userID, hostID, agentprotocol.TokenHash(code)); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(agentEnrollInput{Code: code, Version: "test"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents/enroll", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	f.handler.enrollAgent(recorder, req)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		DeviceID    string `json:"device_id"`
		DeviceToken string `json:"device_token"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.DeviceID != hostID || !strings.HasPrefix(response.DeviceToken, "mta_") {
		t.Fatalf("enrollment did not preserve device identity: %#v", response)
	}
	var connectionType, authType, hostname string
	var tokenHash string
	if err := f.db.QueryRowContext(ctx, `SELECT connection_type,auth_type,hostname,agent_token_hash FROM hosts WHERE id=$1`, hostID).Scan(&connectionType, &authType, &hostname, &tokenHash); err != nil {
		t.Fatal(err)
	}
	if connectionType != "hybrid" || authType != "password" || hostname != "192.0.2.15" || tokenHash == "" {
		t.Fatalf("SSH identity was not preserved while linking Agent: type=%s auth=%s host=%s token=%t", connectionType, authType, hostname, tokenHash != "")
	}

	agentReq := httptest.NewRequest(http.MethodGet, "/api/v1/agent/next", nil)
	agentReq.Header.Set("Authorization", "Bearer "+response.DeviceToken)
	gotHostID, err := f.handler.authenticateAgent(agentReq)
	if err != nil || gotHostID != hostID {
		t.Fatalf("hybrid Agent authentication host=%q err=%v", gotHostID, err)
	}
}

func TestMCPDeviceChannelSelectionForHybridDatabaseRows(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	applyHybridDeviceMigration(t, f)
	ctx := context.Background()
	var hostID string
	if err := f.db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,agent_token_hash) VALUES($1,'hybrid','192.0.2.16',22,'operator','private_key','hybrid','hashed-agent-token') RETURNING id::text`, f.userID).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	channel, err := f.handler.preferredDeviceChannel(ctx, f.userID, hostID)
	if err != nil || channel != "ssh" {
		t.Fatalf("offline hybrid channel=%q err=%v; want ssh", channel, err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE hosts SET agent_last_seen_at=now() WHERE id=$1`, hostID); err != nil {
		t.Fatal(err)
	}
	channel, err = f.handler.preferredDeviceChannel(ctx, f.userID, hostID)
	if err != nil || channel != "agent" {
		t.Fatalf("online hybrid channel=%q err=%v; want agent", channel, err)
	}

	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(context.Background(), serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "hybrid-device-list-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "hosts_list"})
	if err != nil || result == nil || result.IsError {
		t.Fatalf("hosts_list result=%#v err=%v", result, err)
	}
	encoded, _ := json.Marshal(result.StructuredContent)
	if strings.Count(string(encoded), hostID) != 1 {
		t.Fatalf("hybrid identity should be listed exactly once: %s", encoded)
	}
	if !strings.Contains(string(encoded), `"connection_type":"hybrid"`) || !strings.Contains(string(encoded), `"agent_online":true`) || !strings.Contains(string(encoded), `"ssh_available":true`) {
		t.Fatalf("hybrid transports missing from device record: %s", encoded)
	}
	deviceResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_devices"})
	if err != nil || deviceResult == nil || deviceResult.IsError {
		t.Fatalf("list_devices result=%#v err=%v", deviceResult, err)
	}
	deviceJSON, _ := json.Marshal(deviceResult.StructuredContent)
	if strings.Count(string(deviceJSON), hostID) != 1 {
		t.Fatalf("list_devices duplicated or omitted the unified device identity: %s", deviceJSON)
	}

}

func TestRESTAgentEnrollmentCreatesAndRedeemsCodeForExistingSSHDevice(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	applyHybridDeviceMigration(t, f)
	f.handler.mcpPublicOrigin = "https://dev.terminal.momken.com"

	payload, _ := json.Marshal(agentEnrollmentInput{HostID: f.hostID})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/agents/enrollments", bytes.NewReader(payload))
	response := httptest.NewRecorder()
	f.handler.createAgentEnrollment(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create enrollment status=%d body=%s", response.Code, response.Body.String())
	}
	var enrollment struct {
		Code      string `json:"code"`
		ServerURL string `json:"server_url"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &enrollment); err != nil {
		t.Fatal(err)
	}
	if enrollment.Code == "" || enrollment.ServerURL != "https://dev.terminal.momken.com" {
		t.Fatalf("invalid enrollment response: %#v", enrollment)
	}

	var linkedHostID string
	if err := f.db.QueryRowContext(context.Background(), `SELECT host_id::text FROM agent_enrollments WHERE code_hash=$1 AND user_id=$2`, agentprotocol.TokenHash(enrollment.Code), f.userID).Scan(&linkedHostID); err != nil {
		t.Fatal(err)
	}
	if linkedHostID != f.hostID {
		t.Fatalf("enrollment host_id=%s want existing SSH identity %s", linkedHostID, f.hostID)
	}

	redeemPayload, _ := json.Marshal(agentEnrollInput{Code: enrollment.Code, Version: "rest-enrollment-test"})
	redeemRequest := httptest.NewRequest(http.MethodPost, "/api/v1/agents/enroll", bytes.NewReader(redeemPayload))
	redeemResponse := httptest.NewRecorder()
	f.handler.enrollAgent(redeemResponse, redeemRequest)
	if redeemResponse.Code != http.StatusCreated {
		t.Fatalf("redeem enrollment status=%d body=%s", redeemResponse.Code, redeemResponse.Body.String())
	}
	var enrolled struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal(redeemResponse.Body.Bytes(), &enrolled); err != nil {
		t.Fatal(err)
	}
	if enrolled.DeviceID != f.hostID {
		t.Fatalf("enrollment created device %s; want existing device %s", enrolled.DeviceID, f.hostID)
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), `SELECT count(*) FROM hosts WHERE user_id=$1`, f.userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("device inventory count=%d want 1", count)
	}
}

func TestAgentEnrollmentRejectsLegacyUnlinkedEnrollmentCode(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	applyHybridDeviceMigration(t, f)
	code, err := randomAgentSecret("mtenroll_", 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(context.Background(), `INSERT INTO agent_enrollments(user_id,name,host_id,code_hash,expires_at) VALUES($1,'legacy-agent-only',NULL,$2,now()+interval '10 minutes')`, f.userID, agentprotocol.TokenHash(code)); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(agentEnrollInput{Code: code, Version: "legacy-unlinked-test"})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/agents/enroll", bytes.NewReader(payload))
	response := httptest.NewRecorder()
	f.handler.enrollAgent(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("unlinked legacy enrollment status=%d body=%s; want 409", response.Code, response.Body.String())
	}
	var count int
	if err := f.db.QueryRowContext(context.Background(), `SELECT count(*) FROM hosts WHERE user_id=$1`, f.userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("legacy Agent-only enrollment created a device; host count=%d", count)
	}
}
