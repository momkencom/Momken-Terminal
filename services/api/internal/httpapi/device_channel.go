package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
)

type DeviceCapability string

const (
	CapabilityCommandExecution    DeviceCapability = "command.exec"
	CapabilityFilesystemRead      DeviceCapability = "filesystem.read"
	CapabilityFilesystemWrite     DeviceCapability = "filesystem.write"
	CapabilityFilesystemManage    DeviceCapability = "filesystem.manage"
	CapabilityInteractiveTerminal DeviceCapability = "terminal.interactive"
	CapabilitySystemMonitoring    DeviceCapability = "system.monitoring"
	CapabilityDockerManagement    DeviceCapability = "docker.manage"
	CapabilityServiceManagement   DeviceCapability = "service.manage"
	CapabilitySSHTunnel           DeviceCapability = "ssh.tunnel"
	CapabilityLocalMCP            DeviceCapability = "local_mcp.execute"
	CapabilityPrivilegedOperation DeviceCapability = "privileged.execute"
)

var agentCapabilityRegistry = map[DeviceCapability]struct{}{
	CapabilityCommandExecution:    {},
	CapabilityFilesystemRead:      {},
	CapabilityFilesystemWrite:     {},
	CapabilityFilesystemManage:    {},
	CapabilityInteractiveTerminal: {},
	CapabilitySystemMonitoring:    {},
	CapabilityDockerManagement:    {},
	CapabilityServiceManagement:   {},
	CapabilityLocalMCP:            {},
	// Privileged requests are transported only through the unprivileged Agent
	// to its local root broker; SSH must never be treated as an equivalent path.
	CapabilityPrivilegedOperation: {},
}

var sshCapabilityRegistry = map[DeviceCapability]struct{}{
	CapabilityCommandExecution:    {},
	CapabilityFilesystemRead:      {},
	CapabilityFilesystemWrite:     {},
	CapabilityFilesystemManage:    {},
	CapabilityInteractiveTerminal: {},
	CapabilitySystemMonitoring:    {},
	CapabilityDockerManagement:    {},
	CapabilityServiceManagement:   {},
	CapabilitySSHTunnel:           {},
}

func agentSupportsCapability(capability DeviceCapability) bool {
	_, ok := agentCapabilityRegistry[capability]
	return ok
}

func sshSupportsCapability(capability DeviceCapability) bool {
	_, ok := sshCapabilityRegistry[capability]
	return ok
}

func capabilityForAgentTask(kind string) (DeviceCapability, bool) {
	switch kind {
	case "fs_list", "fs_read", "fs_download":
		return CapabilityFilesystemRead, true
	case "fs_write", "fs_upload":
		return CapabilityFilesystemWrite, true
	case "fs_delete", "fs_rename", "fs_mkdir":
		return CapabilityFilesystemManage, true
	case "terminal_open":
		return CapabilityInteractiveTerminal, true
	case "job_exec":
		return CapabilityCommandExecution, true
	case "local_mcp_discover", "local_mcp_call":
		return CapabilityLocalMCP, true
	case "privileged_operation":
		return CapabilityPrivilegedOperation, true
	default:
		return "", false
	}
}

var errAgentUnavailable = errors.New("Agent transport unavailable")
var errAgentCapabilityUnsupported = errors.New("Agent capability unsupported")
var errAgentExecutionUnknown = errors.New("Agent execution outcome unknown")
var errDeviceCapabilityUnsupported = errors.New("device capability unsupported")

// selectDeviceChannel chooses a transport for one requested capability.
// A hybrid device always retains SSH as a safe fallback; Agent-only devices never
// silently switch to an unconfigured SSH connection.
func selectDeviceChannel(connectionType string, agentOnline bool, capability DeviceCapability) (string, error) {
	switch connectionType {
	case "ssh":
		if !sshSupportsCapability(capability) {
			return "", fmt.Errorf("%w: %s", errDeviceCapabilityUnsupported, capability)
		}
		return "ssh", nil
	case "agent":
		if !agentSupportsCapability(capability) {
			return "agent", fmt.Errorf("%w: %s", errAgentCapabilityUnsupported, capability)
		}
		if !agentOnline {
			return "agent", errAgentUnavailable
		}
		return "agent", nil
	case "hybrid":
		if agentOnline && agentSupportsCapability(capability) {
			return "agent", nil
		}
		if sshSupportsCapability(capability) {
			return "ssh", nil
		}
		if agentSupportsCapability(capability) {
			return "agent", errAgentUnavailable
		}
		return "", fmt.Errorf("%w: %s", errDeviceCapabilityUnsupported, capability)
	default:
		// Older host rows without a connection_type are treated as SSH unless
		// their legacy auth_type is explicitly Agent-backed by the caller.
		if !sshSupportsCapability(capability) {
			return "", fmt.Errorf("%w: %s", errDeviceCapabilityUnsupported, capability)
		}
		return "ssh", nil
	}
}

// preferredMCPDeviceChannel remains for older callers and session metadata.
// Operation handlers should pass an explicit capability to usesAgentChannel.
func preferredMCPDeviceChannel(connectionType string, agentOnline bool) string {
	channel, err := selectDeviceChannel(connectionType, agentOnline, CapabilityCommandExecution)
	if channel == "agent" {
		return "agent"
	}
	if err != nil {
		return "ssh"
	}
	return channel
}

func deviceChannelForHost(host terminal.HostConfig, capability DeviceCapability) (string, error) {
	connectionType := host.ConnectionType
	if connectionType == "" && host.AuthType == "agent" {
		connectionType = "agent"
	}
	return selectDeviceChannel(connectionType, host.AgentOnline, capability)
}

func usesAgentChannel(host terminal.HostConfig, requested ...DeviceCapability) bool {
	capability := CapabilityCommandExecution
	if len(requested) > 0 {
		capability = requested[0]
	}
	channel, _ := deviceChannelForHost(host, capability)
	return channel == "agent"
}

func shouldFallbackToSSH(err error) bool {
	return errors.Is(err, errAgentUnavailable) || errors.Is(err, errAgentCapabilityUnsupported)
}

// shouldFallbackToSSHForCapability prevents transport fallback when SSH cannot
// provide the requested capability (notably privileged broker execution).
func shouldFallbackToSSHForCapability(err error, capability DeviceCapability) bool {
	return sshSupportsCapability(capability) && shouldFallbackToSSH(err)
}

func (h *Handler) preferredDeviceChannel(ctx context.Context, userID, hostID string) (string, error) {
	var connectionType string
	var agentOnline bool
	err := h.db.QueryRowContext(ctx, `SELECT connection_type,COALESCE(agent_last_seen_at>now()-interval '90 seconds',false) FROM hosts WHERE id=$1 AND user_id=$2`, hostID, userID).Scan(&connectionType, &agentOnline)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", err
		}
		return "", err
	}
	return preferredMCPDeviceChannel(connectionType, agentOnline), nil
}

// The legacy MCP session and tunnel APIs use the SSH session manager. The newer
// terminal_session_* APIs support Agent PTYs and fall back to SSH for hybrid devices.
func supportsInteractiveSSH(connectionType string) bool {
	return connectionType == "ssh" || connectionType == "hybrid"
}
