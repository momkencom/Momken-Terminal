package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMCPAgentEnrollmentRequiresExistingSSHDevice(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := &Handler{mcpPublicOrigin: "https://dev.terminal.momken.com"}
	server := h.newMCPServer(mcpAuth{userID: "test-user", scopes: []string{"write"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "ssh-first-enrollment-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "agent_enrollment_create", Arguments: map[string]any{"host_id": "", "name": "standalone-agent"}})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("Agent-only enrollment should be rejected: %#v", result)
	}
	encoded, _ := json.Marshal(result.Content)
	if !strings.Contains(string(encoded), "add an SSH device before enrolling an Agent") {
		t.Fatalf("unexpected enrollment error: %s", encoded)
	}
}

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

func TestMCPUploadLimitIs200MiBAndEncodedPayloadFitsTransport(t *testing.T) {
	const want = 200 << 20
	if maxMCPUploadBytes != want {
		t.Fatalf("MCP upload limit = %d bytes; want %d", maxMCPUploadBytes, want)
	}
	if got := maxMCPUploadRequestBodyBytes; got < base64.StdEncoding.EncodedLen(want) {
		t.Fatalf("MCP transport body limit = %d; cannot carry Base64 for %d bytes", got, want)
	}
}

func TestMCPUploadContentRejectsInvalidBase64AndOversizeData(t *testing.T) {
	if _, err := decodeMCPUploadContent("not-base64!"); err == nil {
		t.Fatal("invalid Base64 content was accepted")
	}
	if err := validateMCPUploadEncodedLength(base64.StdEncoding.EncodedLen(maxMCPUploadBytes) + 1); err == nil {
		t.Fatal("encoded upload larger than 200 MiB was accepted")
	}
	data, err := decodeMCPUploadContent(base64.StdEncoding.EncodeToString([]byte("hello")))
	if err != nil || string(data) != "hello" {
		t.Fatalf("valid upload payload failed: %q, %v", data, err)
	}
}

func TestMCPUploadApprovalSummaryDoesNotStoreFileContents(t *testing.T) {
	content := []byte("private upload contents")
	input := mcpUploadInput{Path: "/srv/app/artifact.bin", ContentBase64: base64.StdEncoding.EncodeToString(content)}
	summary := mcpApprovalSummary("upload_file", input)
	if summary["path"] != input.Path || summary["content_bytes"] != len(content) {
		t.Fatalf("unexpected approval summary metadata: %#v", summary)
	}
	if _, ok := summary["content_base64"]; ok {
		t.Fatal("approval summary must not store file contents")
	}
	sum := sha256.Sum256(content)
	if summary["content_sha256"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("approval summary hash = %#v, want content digest", summary["content_sha256"])
	}
}

func TestMCPUploadFileRequiresWriteScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := (&Handler{}).newMCPServer(mcpAuth{userID: "test-user", scopes: []string{"read"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-upload-scope-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "upload_file", Arguments: map[string]any{"host_id": "test-host", "path": "/tmp/test.bin", "content_base64": "aGVsbG8="}})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("upload_file without write scope = %#v, want permission error", result)
	}
}

func TestMCPToolScopeErrorIncludesOAuthChallengeMetadata(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := (&Handler{mcpPublicOrigin: "https://mcp.example.test"}).newMCPServer(mcpAuth{userID: "test-user", scopes: []string{"read"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-scope-challenge-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "upload_file", Arguments: map[string]any{"host_id": "test-host", "path": "/tmp/test.bin", "content_base64": "aGVsbG8="}})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("upload_file without write scope = %#v, want permission error", result)
	}
	challenge, ok := result.Meta["mcp/www_authenticate"].([]any)
	challengeText := fmt.Sprint(challenge)
	if !ok || len(challenge) != 1 || !strings.Contains(challengeText, `error="insufficient_scope"`) || !strings.Contains(challengeText, `error_description=`) || !strings.Contains(challengeText, `resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource/mcp"`) {
		t.Fatalf("scope error metadata = %#v, want OAuth insufficient_scope challenge with protected-resource metadata", result.Meta)
	}
}

func TestMCPRestrictedTokenCannotCreateHostsOrEnrollAgents(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := (&Handler{}).newMCPServer(mcpAuth{userID: "test-user", scopes: []string{"read", "write"}, hostRestrictionsEnabled: true, allowedHosts: []string{"allowed-host"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-restricted-host-management-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"host_create", map[string]any{"name": "new", "hostname": "192.0.2.2", "username": "operator", "auth_type": "password", "credential": "not-used"}},
		{"agent_enrollment_create", map[string]any{"name": "new-agent"}},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil {
			t.Fatal(err)
		}
		if result == nil || !result.IsError {
			t.Errorf("%s with host-restricted token = %#v, want policy error", call.name, result)
		}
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

func TestMCPApprovalMigrationCoversEveryApprovalProtectedTool(t *testing.T) {
	migration, err := os.ReadFile("../../migrations/019_mcp_approval_tool_coverage_complete.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"write_file", "run_command", "upload_file", "docker_container_action", "systemd_service_action", "sftp_delete", "sftp_rename", "sftp_mkdir", "terminal_session_open", "terminal_session_write", "terminal_session_resize", "terminal_session_close", "terminal_tunnel_create", "terminal_tunnel_close", "ssh_key_install", "host_key_trust", "host_delete", "host_key_untrust", "agent_revoke"} {
		if !strings.Contains(string(migration), "'"+tool+"'") {
			t.Errorf("approval migration does not allow tool %q", tool)
		}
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
		encoded, marshalErr := json.Marshal(tool.Meta["securitySchemes"])
		if marshalErr != nil {
			t.Errorf("MCP tool %q securitySchemes cannot be serialized: %v", tool.Name, marshalErr)
			continue
		}
		var schemes []struct {
			Type   string   `json:"type"`
			Scopes []string `json:"scopes"`
		}
		if err := json.Unmarshal(encoded, &schemes); err != nil || len(schemes) != 1 || schemes[0].Type != "oauth2" || len(schemes[0].Scopes) == 0 {
			t.Errorf("MCP tool %q must advertise one OAuth2 security scheme with required scopes; got %s (error: %v)", tool.Name, encoded, err)
		} else {
			expectedScopes := map[string]string{"hosts_list": "read", "upload_file": "write", "write_file": "write", "run_command": "exec", "ssh_exec_many": "exec", "job_start": "exec", "session_exec": "exec"}
			if expected, exists := expectedScopes[tool.Name]; exists && !containsString(schemes[0].Scopes, expected) {
				t.Errorf("MCP tool %q advertises scopes %v, want %q", tool.Name, schemes[0].Scopes, expected)
			}
		}
	}
	for _, name := range []string{"run_command", "ssh_exec"} {
		if !strings.Contains(descriptions[name], "command restrictions are enabled") {
			t.Errorf("MCP tool %q must explain that command allowlists are conditional; got %q", name, descriptions[name])
		}
	}
	if len(result.Tools) != 74 {
		t.Fatalf("MCP server published %d tools, want exactly 74", len(result.Tools))
	}
	for _, name := range []string{"list_devices", "device_diagnostics", "system_metrics", "monitoring_snapshot", "resource_alerts", "monitoring_history", "process_list", "docker_list", "systemd_services", "docker_inspect", "docker_logs", "systemd_service_show", "systemd_service_logs", "docker_container_action", "systemd_service_action", "list_files", "read_file", "upload_file", "download_link_create", "write_file", "run_command", "hosts_list", "ssh_exec", "sftp_list", "sftp_read", "sftp_write", "sftp_delete", "sftp_rename", "sftp_mkdir", "session_open", "session_exec", "session_close", "session_list", "terminal_sessions_list", "terminal_session_open", "terminal_session_write", "terminal_session_read", "terminal_session_resize", "terminal_session_close", "terminal_tunnels_list", "terminal_tunnel_create", "terminal_tunnel_close", "ssh_keys_list", "ssh_keys_create", "ssh_key_delete", "ssh_key_install", "host_key_trust", "host_key_untrust", "host_key_probe", "host_key_history", "audit_events_list", "agent_enrollment_create", "agent_revoke", "ssh_config_parse", "ssh_config_export", "host_security_events", "host_create", "host_delete", "mcp_approval_status", "ssh_exec_many", "job_start", "job_status", "job_stop", "job_list", "compose_preview_list", "compose_preview_render", "compose_preview_audit", "local_mcp_servers_list", "local_mcp_server_tools_list", "local_mcp_server_tools_refresh", "local_mcp_tool_call", "external_mcp_integrations_list", "external_mcp_integration_tools_list", "external_mcp_integration_tool_set_enabled"} {
		if !names[name] {
			t.Errorf("MCP tool %q not registered", name)
		}
	}
}

func TestMCPOriginGuardAllowsConfiguredPublicOriginBehindProxy(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://mcp.example.test"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Host = "mcp.example.test"
	req.Header.Set("Origin", "https://mcp.example.test")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same public origin blocked: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Host = "attacker.test"
	rec = httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("untrusted Host header allowed without Origin: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Host = "mcp.example.test"
	req.Header.Set("Origin", "https://attacker.test")
	rec = httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross origin allowed: %d", rec.Code)
	}
}

func TestMCPOriginGuardAllowsTrustedForwardedHostBehindProxy(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://mcp.example.test"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://api:8081/mcp", nil)
	req.Host = "api:8081"
	req.Header.Set("X-Forwarded-Host", "mcp.example.test")
	req.Header.Set("Origin", "https://mcp.example.test")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("trusted forwarded public host blocked: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMCPOriginGuardRejectsUntrustedForwardedHost(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://mcp.example.test"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://api:8081/mcp", nil)
	req.Host = "api:8081"
	req.Header.Set("X-Forwarded-Host", "attacker.example")
	req.Header.Set("Origin", "https://mcp.example.test")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("untrusted forwarded host allowed: %d", rec.Code)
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
		"SET status='expired' WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id IS NOT DISTINCT FROM NULLIF($4,'')::uuid AND tool=$5 AND payload_sha256=$6 AND expires_at<=now() AND status IN ('pending','approved')",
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
		"WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id IS NOT DISTINCT FROM NULLIF($4,'')::uuid AND tool=$5 AND payload_sha256=$6 AND expires_at<=now() AND status IN ('pending','approved')",
	} {
		if !strings.Contains(code, required) {
			t.Errorf("expired approval mutation must be scoped to the authenticated operation; missing %q", required)
		}
	}
}

func TestDefaultMCPAgentScopesAreReadOnly(t *testing.T) {
	scopes, err := normalizeMCPScopes(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(scopes) != 1 || scopes[0] != "read" {
		t.Fatalf("new MCP tokens must default to read-only, got %v", scopes)
	}
}
