package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMCPBearerTokenParsing(t *testing.T) {
	cases := []struct {
		header, want string
		ok           bool
	}{{"Bearer mcp_abc123", "mcp_abc123", true}, {"bearer mcp_abc123", "mcp_abc123", true}, {"Basic abc", "", false}, {"Bearer ", "", false}, {"Bearer a b", "", false}}
	for _, tc := range cases {
		got, ok := bearerToken(tc.header)
		if got != tc.want || ok != tc.ok {
			t.Errorf("bearerToken(%q)=(%q,%v), want (%q,%v)", tc.header, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMCPScopesAreValidatedAndHierarchical(t *testing.T) {
	scopes, err := normalizeMCPScopes([]string{"exec"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasMCPScope(scopes, "read") || !hasMCPScope(scopes, "write") || !hasMCPScope(scopes, "exec") {
		t.Fatalf("exec scope should imply read and write: %v", scopes)
	}
	if _, err := normalizeMCPScopes([]string{"admin"}); err == nil {
		t.Fatal("unknown scope accepted")
	}
}

func TestMCPAdminKeyRequiredAndConstantTimeCompared(t *testing.T) {
	h := &Handler{mcpAdminKey: "0123456789abcdef0123456789abcdef"}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Momken-Admin-Key", h.mcpAdminKey)
	rec := httptest.NewRecorder()
	if !h.requireMCPAdmin(rec, req) {
		t.Fatal("valid admin key rejected")
	}
	req = httptest.NewRequest("GET", "/", nil)
	rec = httptest.NewRecorder()
	if h.requireMCPAdmin(rec, req) || rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key accepted or wrong status: %d", rec.Code)
	}
	h.mcpAdminKey = "short"
	req = httptest.NewRequest("GET", "/", nil)
	rec = httptest.NewRecorder()
	if h.requireMCPAdmin(rec, req) || rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("weak server key should disable management: %d", rec.Code)
	}
}

func TestMCPDownloadLinkRequiresReadScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := (&Handler{}).newMCPServer(mcpAuth{userID: "test-user"})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-download-scope-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "download_link_create", Arguments: map[string]any{"host_id": "test-host", "path": "/tmp/test.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("download_link_create without read scope = %#v, want permission error", result)
	}
}

func TestMCPServerPublishesExpectedTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := (&Handler{}).newMCPServer(mcpAuth{userID: "test-user", scopes: []string{"read", "write", "exec"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	descriptions := map[string]string{}
	for _, tool := range result.Tools {
		names[tool.Name] = true
		descriptions[tool.Name] = tool.Description
	}
	for _, name := range []string{"run_command", "ssh_exec"} {
		if !strings.Contains(descriptions[name], "command restrictions are enabled") {
			t.Errorf("MCP tool %q must explain that command allowlists are conditional; got %q", name, descriptions[name])
		}
	}
	for _, name := range []string{"list_devices", "device_diagnostics", "system_metrics", "process_list", "docker_list", "systemd_services", "docker_inspect", "docker_logs", "systemd_service_show", "systemd_service_logs", "docker_container_action", "systemd_service_action", "list_files", "read_file", "download_link_create", "write_file", "run_command", "hosts_list", "ssh_exec", "sftp_list", "sftp_read", "sftp_write", "sftp_delete", "sftp_rename", "sftp_mkdir", "session_open", "session_exec", "session_close", "session_list", "ssh_exec_many", "job_start", "job_status", "job_stop", "job_list", "compose_preview_list", "compose_preview_render", "compose_preview_audit"} {
		if !names[name] {
			t.Errorf("MCP tool %q not registered", name)
		}
	}
}

func TestMCPOriginGuardAllowsConfiguredPublicOriginBehindProxy(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://mcp.example.test"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Host = "127.0.0.1:8081"
	req.Header.Set("Origin", "https://mcp.example.test")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same public origin blocked: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Header.Set("Origin", "https://attacker.test")
	rec = httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross origin allowed: %d", rec.Code)
	}
}

func TestMCPOriginGuardRejectsCrossSiteFetchAndMalformedOrigin(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "http://127.0.0.1:3000"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site fetch allowed: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Header.Set("Origin", "null")
	rec = httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("malformed origin allowed: %d", rec.Code)
	}
}

func TestMCPHostAuthorizationKeepsLegacyTokensAndRestrictsConfiguredTokens(t *testing.T) {
	if mcpHostAllowed(nil, "host-1") {
		t.Fatal("configured token with empty host list must deny access")
	}
	if !mcpHostAllowed([]string{"host-1"}, "host-1") || mcpHostAllowed([]string{"host-1"}, "host-2") {
		t.Fatal("configured token must only access explicitly allowed hosts")
	}
}

func TestMCPPathPolicyUsesDirectoryBoundariesAndRejectsTraversal(t *testing.T) {
	allowed := []string{"/srv/app", "/var/log/app.log"}
	for _, path := range []string{"/srv/app", "/srv/app/config.yml", "/var/log/app.log"} {
		if !mcpPathAllowed(allowed, path) {
			t.Errorf("expected %q to be allowed", path)
		}
	}
	for _, path := range []string{"/srv/application/secrets", "/srv/app/../etc/passwd", "relative/file", "/var/log/app.log.bak", "/etc/passwd"} {
		if mcpPathAllowed(allowed, path) {
			t.Errorf("expected %q to be denied", path)
		}
	}
	if mcpPathAllowed(nil, "/srv/app/file") {
		t.Fatal("empty allowlist must deny all paths")
	}
}

func TestMCPCommandPolicyRequiresExactAllowlistMatch(t *testing.T) {
	allowed := []string{"git status --short", "systemctl status nginx"}
	for _, command := range allowed {
		if !mcpCommandAllowed(allowed, command) {
			t.Errorf("expected exact command %q to be allowed", command)
		}
	}
	for _, command := range []string{"git status", "git status --short; rm -rf /", " systemctl status nginx", "systemctl restart nginx"} {
		if mcpCommandAllowed(allowed, command) {
			t.Errorf("expected command %q to be denied", command)
		}
	}
	if mcpCommandAllowed(nil, "whoami") {
		t.Fatal("empty command allowlist must deny all commands")
	}
}

func TestNormalizeMCPCommandsRejectsEmptyAndOversizedEntries(t *testing.T) {
	if _, err := normalizeMCPCommands([]string{"git status", ""}); err == nil {
		t.Fatal("empty commands must be rejected")
	}
	if _, err := normalizeMCPCommands([]string{strings.Repeat("x", 16385)}); err == nil {
		t.Fatal("oversized commands must be rejected")
	}
	got, err := normalizeMCPCommands([]string{" git status ", "git status"})
	if err != nil || len(got) != 1 || got[0] != "git status" {
		t.Fatalf("unexpected normalized commands: %#v, %v", got, err)
	}
}

func TestMCPAgentPolicyMigrationDefinesFailClosedControls(t *testing.T) {
	migration, err := os.ReadFile("../../migrations/007_mcp_agent_policies.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(migration)
	for _, required := range []string{
		"require_approval BOOLEAN NOT NULL DEFAULT TRUE",
		"allowed_paths TEXT[] NOT NULL DEFAULT '{}'",
		"path_restrictions_enabled BOOLEAN NOT NULL DEFAULT FALSE",
		"allowed_commands TEXT[] NOT NULL DEFAULT '{}'",
		"command_restrictions_enabled BOOLEAN NOT NULL DEFAULT FALSE",
		"CREATE TABLE IF NOT EXISTS mcp_token_hosts",
		"PRIMARY KEY (token_id, host_id)",
		"CREATE TABLE IF NOT EXISTS mcp_approvals",
		"payload_sha256 BYTEA NOT NULL",
		"payload_summary JSONB NOT NULL DEFAULT '{}'::jsonb",
		"status IN ('pending', 'approved', 'rejected', 'consumed', 'expired')",
		"WHERE status = 'pending'",
	} {
		if !strings.Contains(sql, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}

func TestMCPApprovalPayloadHashBindsToolHostAndPayload(t *testing.T) {
	base := mcpApprovalPayloadHash("write_file", "host-1", map[string]any{"path": "/tmp/a", "content": "one"})
	if bytes.Equal(base, mcpApprovalPayloadHash("write_file", "host-1", map[string]any{"path": "/tmp/a", "content": "two"})) {
		t.Fatal("content change must invalidate approval")
	}
	if bytes.Equal(base, mcpApprovalPayloadHash("write_file", "host-2", map[string]any{"path": "/tmp/a", "content": "one"})) {
		t.Fatal("host change must invalidate approval")
	}
	if bytes.Equal(base, mcpApprovalPayloadHash("run_command", "host-1", map[string]any{"path": "/tmp/a", "content": "one"})) {
		t.Fatal("tool change must invalidate approval")
	}
	if !bytes.Equal(base, mcpApprovalPayloadHash("write_file", "host-1", map[string]any{"path": "/tmp/a", "content": "one"})) {
		t.Fatal("same payload must produce stable hash")
	}
}

func TestMCPApprovalSummaryShowsReviewableDetailsWithoutFileContents(t *testing.T) {
	write := mcpApprovalSummary("write_file", mcpWriteInput{Path: "/srv/app/config.yml", Content: "secret-value", ExpectedSHA256: "old-hash"})
	encoded, _ := json.Marshal(write)
	if strings.Contains(string(encoded), "secret-value") || !strings.Contains(string(encoded), "/srv/app/config.yml") || !strings.Contains(string(encoded), "old-hash") {
		t.Fatalf("write approval summary must show path and expected hash, never file content: %s", encoded)
	}
	command := mcpApprovalSummary("run_command", mcpCommandInput{Command: "systemctl status nginx", TimeoutSeconds: 20})
	encoded, _ = json.Marshal(command)
	if !strings.Contains(string(encoded), "systemctl status nginx") || !strings.Contains(string(encoded), "20") {
		t.Fatalf("command approval summary must show exact command and timeout: %s", encoded)
	}
}

func TestMCPApprovalLifecycleUsesTenMinuteExpiryAndExpiresStaleRequests(t *testing.T) {
	source, err := os.ReadFile("mcp.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(source)
	for _, required := range []string{
		"now()+interval '10 minutes'",
		"SET status='expired' WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id=$4 AND tool=$5 AND payload_sha256=$6 AND expires_at<=now()",
		"SET status='expired' WHERE user_id=$1 AND status='pending' AND expires_at<=now()",
	} {
		if !strings.Contains(code, required) {
			t.Errorf("approval lifecycle missing expiry behavior %q", required)
		}
	}
}

func TestMCPApprovalExpiryMutationIsScopedToAuthenticatedOperation(t *testing.T) {
	source, err := os.ReadFile("mcp.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(source)
	for _, required := range []string{
		"WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id=$4 AND tool=$5 AND payload_sha256=$6 AND expires_at<=now() AND status IN ('pending','approved')",
	} {
		if !strings.Contains(code, required) {
			t.Errorf("expired approval mutation must be scoped to the authenticated operation; missing %q", required)
		}
	}
}

func TestDefaultMCPAgentScopesGrantFullAccess(t *testing.T) {
	scopes, err := normalizeMCPScopes([]string{"read", "write", "exec"})
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"read", "write", "exec"} {
		if !hasMCPScope(scopes, scope) {
			t.Fatalf("full-access agent missing %q: %v", scope, scopes)
		}
	}
}
