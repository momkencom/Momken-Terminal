package httpapi

import (
	"errors"
	"testing"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
)

func TestPreferredMCPDeviceChannel(t *testing.T) {
	cases := []struct {
		name, connectionType string
		agentOnline          bool
		want                 string
	}{
		{"legacy agent remains agent", "agent", false, "agent"},
		{"hybrid prefers online agent", "hybrid", true, "agent"},
		{"hybrid falls back to ssh when agent offline", "hybrid", false, "ssh"},
		{"ssh-only remains ssh", "ssh", true, "ssh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := preferredMCPDeviceChannel(tc.connectionType, tc.agentOnline); got != tc.want {
				t.Fatalf("channel=%q want %q", got, tc.want)
			}
		})
	}
}

func TestUsesAgentChannelForLegacyAndHybridHosts(t *testing.T) {
	cases := []struct {
		name                     string
		hostAuth, connectionType string
		online, want             bool
	}{
		{"legacy agent", "agent", "", false, true},
		{"hybrid online", "private_key", "hybrid", true, true},
		{"hybrid offline", "private_key", "hybrid", false, false},
		{"ssh only", "private_key", "ssh", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := usesAgentChannel(terminal.HostConfig{AuthType: tc.hostAuth, ConnectionType: tc.connectionType, AgentOnline: tc.online})
			if got != tc.want {
				t.Fatalf("usesAgentChannel()=%t want %t", got, tc.want)
			}
		})
	}
}

func TestInteractiveSSHTransportRequiresSSHChannel(t *testing.T) {
	cases := []struct {
		name, connectionType string
		want                 bool
	}{
		{"SSH device", "ssh", true},
		{"hybrid device", "hybrid", true},
		{"Agent-only device", "agent", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := supportsInteractiveSSH(tc.connectionType); got != tc.want {
				t.Fatalf("supportsInteractiveSSH(%q)=%t want %t", tc.connectionType, got, tc.want)
			}
		})
	}
}

func TestSelectDeviceChannelByCapability(t *testing.T) {
	cases := []struct {
		name           string
		connectionType string
		agentOnline    bool
		capability     DeviceCapability
		wantChannel    string
		wantError      error
	}{
		{"hybrid prefers Agent for filesystem read", "hybrid", true, CapabilityFilesystemRead, "agent", nil},
		{"hybrid falls back to SSH when Agent offline", "hybrid", false, CapabilityFilesystemRead, "ssh", nil},
		{"hybrid uses SSH when Agent lacks tunnel capability", "hybrid", true, CapabilitySSHTunnel, "ssh", nil},
		{"SSH device uses SSH", "ssh", true, CapabilityCommandExecution, "ssh", nil},
		{"SSH device supports port forwarding", "ssh", true, CapabilitySSHTunnel, "ssh", nil},
		{"Agent-only offline remains on Agent and reports unavailable", "agent", false, CapabilityFilesystemRead, "agent", errAgentUnavailable},
		{"Agent-only supports local MCP when online", "agent", true, CapabilityLocalMCP, "agent", nil},
		{"Agent-only local MCP reports unavailable when offline", "agent", false, CapabilityLocalMCP, "agent", errAgentUnavailable},
		{"Agent-only privileged broker capability is available online", "agent", true, CapabilityPrivilegedOperation, "agent", nil},
		{"Agent-only privileged broker capability reports offline", "agent", false, CapabilityPrivilegedOperation, "agent", errAgentUnavailable},
		{"hybrid privileged broker capability never falls back to SSH", "hybrid", false, CapabilityPrivilegedOperation, "agent", errAgentUnavailable},
		{"SSH-only device cannot provide privileged broker capability", "ssh", true, CapabilityPrivilegedOperation, "", errDeviceCapabilityUnsupported},
		{"Agent-only unsupported capability is typed", "agent", true, CapabilitySSHTunnel, "agent", errAgentCapabilityUnsupported},
		{"SSH-only rejects Agent-only local MCP capability", "ssh", true, CapabilityLocalMCP, "", errDeviceCapabilityUnsupported},
		{"hybrid prefers Agent for local MCP", "hybrid", true, CapabilityLocalMCP, "agent", nil},
		{"hybrid does not fall back to unsupported SSH for local MCP", "hybrid", false, CapabilityLocalMCP, "agent", errAgentUnavailable},
		{"unknown capability is rejected", "hybrid", true, DeviceCapability("unknown"), "", errDeviceCapabilityUnsupported},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := selectDeviceChannel(tc.connectionType, tc.agentOnline, tc.capability)
			if got != tc.wantChannel {
				t.Fatalf("channel=%q want %q", got, tc.wantChannel)
			}
			if tc.wantError == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantError != nil && !errors.Is(err, tc.wantError) {
				t.Fatalf("error=%v want errors.Is(_, %v)", err, tc.wantError)
			}
		})
	}
}

func TestAgentTaskCapabilityRegistry(t *testing.T) {
	cases := map[string]DeviceCapability{
		"fs_list":              CapabilityFilesystemRead,
		"fs_read":              CapabilityFilesystemRead,
		"fs_download":          CapabilityFilesystemRead,
		"fs_write":             CapabilityFilesystemWrite,
		"fs_upload":             CapabilityFilesystemWrite,
		"fs_delete":             CapabilityFilesystemManage,
		"fs_rename":             CapabilityFilesystemManage,
		"fs_mkdir":              CapabilityFilesystemManage,
		"terminal_open":         CapabilityInteractiveTerminal,
		"job_exec":              CapabilityCommandExecution,
		"local_mcp_discover":    CapabilityLocalMCP,
		"local_mcp_call":        CapabilityLocalMCP,
		"privileged_operation": CapabilityPrivilegedOperation,
	}
	for task, want := range cases {
		if got, ok := capabilityForAgentTask(task); !ok || got != want {
			t.Fatalf("task %q capability=%q supported=%t want=%q", task, got, ok, want)
		}
	}
	if _, ok := capabilityForAgentTask("future_unknown_task"); ok {
		t.Fatal("unknown Agent task was treated as supported")
	}
}

func TestPrivilegedCapabilityNeverFallsBackToSSH(t *testing.T) {
	for _, err := range []error{errAgentUnavailable, errAgentCapabilityUnsupported} {
		if shouldFallbackToSSHForCapability(err, CapabilityPrivilegedOperation) {
			t.Fatalf("privileged capability unexpectedly permits SSH fallback for %v", err)
		}
	}
	if !shouldFallbackToSSHForCapability(errAgentUnavailable, CapabilityFilesystemRead) {
		t.Fatal("ordinary filesystem capability should retain hybrid SSH fallback")
	}
}

func TestShouldFallbackToSSHOnlyForSafePreExecutionFailures(t *testing.T) {
	if !shouldFallbackToSSH(errAgentUnavailable) {
		t.Fatal("unavailable Agent should permit SSH fallback")
	}
	if !shouldFallbackToSSH(errAgentCapabilityUnsupported) {
		t.Fatal("unsupported Agent capability should permit SSH fallback")
	}
	if shouldFallbackToSSH(errAgentExecutionUnknown) {
		t.Fatal("uncertain Agent execution must never trigger automatic SSH replay")
	}
	if shouldFallbackToSSH(errors.New("permission denied")) {
		t.Fatal("arbitrary Agent errors must not trigger fallback")
	}
}
