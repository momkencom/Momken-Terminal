package httpapi

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAllMCPReadWriteToolsAdvertiseTheirRequiredScopes(t *testing.T) {
	expected := map[string]string{
		"list_devices": "read", "device_diagnostics": "read", "system_metrics": "read", "monitoring_snapshot": "read",
		"resource_alerts": "read", "monitoring_history": "read", "process_list": "read", "docker_list": "read",
		"systemd_services": "read", "docker_inspect": "read", "docker_logs": "read", "systemd_service_show": "read",
		"systemd_service_logs": "read", "list_files": "read", "read_file": "read", "download_link_create": "read",
		"hosts_list": "read", "sftp_list": "read", "sftp_read": "read", "job_status": "read", "job_list": "read",
		"session_list": "read", "terminal_sessions_list": "read", "terminal_session_read": "read", "terminal_tunnels_list": "read",
		"ssh_keys_list": "read", "ssh_config_parse": "read", "ssh_config_export": "read", "host_security_events": "read",
		"host_key_probe": "read", "host_key_history": "read", "audit_events_list": "read", "mcp_approval_status": "read",
		"compose_preview_list": "read", "compose_preview_render": "read", "compose_preview_audit": "read",
		"local_mcp_servers_list": "read", "local_mcp_server_tools_list": "read",
		"external_mcp_integrations_list": "read", "external_mcp_integration_tools_list": "read",
		"external_mcp_integration_tool_set_enabled": "write",
		"upload_file": "write", "write_file": "write", "sftp_write": "write", "sftp_delete": "write",
		"sftp_rename": "write", "sftp_mkdir": "write", "ssh_keys_create": "write", "ssh_key_delete": "write",
		"ssh_key_install": "write", "host_key_trust": "write", "host_key_untrust": "write", "agent_enrollment_create": "write",
		"agent_revoke": "write", "host_create": "write", "host_delete": "write",
		"run_command": "exec", "ssh_exec": "exec", "ssh_exec_many": "exec", "docker_container_action": "exec",
		"systemd_service_action": "exec", "job_start": "exec", "job_stop": "exec", "session_open": "exec",
		"session_exec": "exec", "session_close": "exec", "terminal_session_open": "exec", "terminal_session_write": "exec",
		"terminal_session_resize": "exec", "terminal_session_close": "exec", "terminal_tunnel_create": "exec",
		"terminal_tunnel_close": "exec", "local_mcp_tool_call": "exec", "local_mcp_server_tools_refresh": "exec",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	server := (&Handler{}).newMCPServer(mcpAuth{userID: "scope-matrix", scopes: []string{"read", "write", "exec"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-scope-matrix", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != len(expected) {
		t.Fatalf("tool count=%d, expected scope matrix size=%d", len(result.Tools), len(expected))
	}
	seen := make(map[string]bool, len(result.Tools))
	for _, tool := range result.Tools {
		want, ok := expected[tool.Name]
		if !ok {
			t.Errorf("tool %q missing from expected scope matrix", tool.Name)
			continue
		}
		seen[tool.Name] = true
		encoded, err := json.Marshal(tool.Meta["securitySchemes"])
		if err != nil {
			t.Errorf("%s: marshal security metadata: %v", tool.Name, err)
			continue
		}
		var schemes []map[string]any
		if err := json.Unmarshal(encoded, &schemes); err != nil || len(schemes) != 1 {
			t.Errorf("%s: invalid security metadata %s (%v)", tool.Name, encoded, err)
			continue
		}
		if schemes[0]["type"] != "oauth2" {
			t.Errorf("%s: expected OAuth2 security scheme, got %#v", tool.Name, schemes[0]["type"])
		}
		rawScopes, ok := schemes[0]["scopes"].([]any)
		if !ok {
			t.Errorf("%s: scopes are missing: %s", tool.Name, encoded)
			continue
		}
		hasExpected := false
		for _, raw := range rawScopes {
			if raw == want {
				hasExpected = true
			}
		}
		if !hasExpected {
			t.Errorf("%s: advertised scopes %#v do not include required %q", tool.Name, rawScopes, want)
		}
	}
	for name := range expected {
		if !seen[name] {
			t.Errorf("expected MCP tool %q was not registered", name)
		}
	}
}
