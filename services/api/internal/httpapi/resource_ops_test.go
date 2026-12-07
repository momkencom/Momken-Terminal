package httpapi

import (
	"strings"
	"testing"
)

func TestDockerResourceCommandsRejectShellInjection(t *testing.T) {
	for _, value := range []string{";id", "container $(id)", "a/b", "", "x' ; id"} {
		if _, err := dockerInspectCommand(value); err == nil {
			t.Errorf("inspect accepted unsafe resource %q", value)
		}
		if _, err := dockerLogsCommand(value, 10); err == nil {
			t.Errorf("logs accepted unsafe resource %q", value)
		}
	}
}

func TestDockerCommandsQuoteValidResourceAndBoundLogs(t *testing.T) {
	cmd, err := dockerInspectCommand("momken-api_1")
	if err != nil || !strings.HasSuffix(cmd, "'momken-api_1'") {
		t.Fatalf("unexpected inspect command %q, %v", cmd, err)
	}
	cmd, err = dockerLogsCommand("api", 300)
	if err != nil || !strings.Contains(cmd, "--tail 300") {
		t.Fatalf("unexpected logs command %q, %v", cmd, err)
	}
	if _, err := dockerLogsCommand("api", 301); err == nil {
		t.Fatal("unbounded log tail accepted")
	}
}

func TestSystemdCommandsNormalizeAndRejectUnsafeUnits(t *testing.T) {
	cmd, err := systemdShowCommand("momken-terminal-api")
	if err != nil || !strings.HasSuffix(cmd, "'momken-terminal-api.service'") {
		t.Fatalf("unexpected show command %q, %v", cmd, err)
	}
	if _, err := systemdLogsCommand("bad;id", 50); err == nil {
		t.Fatal("unsafe unit accepted")
	}
	if _, err := systemdLogsCommand("api.service", -1); err == nil {
		t.Fatal("negative tail accepted")
	}
}

func TestDockerAndSystemdActionsAreAllowlisted(t *testing.T) {
	for _, action := range []string{"start", "stop", "restart"} {
		cmd, err := dockerActionCommand("momken-api", action)
		if err != nil || !strings.HasPrefix(cmd, "docker "+action+" ") {
			t.Fatalf("docker action %q: %q %v", action, cmd, err)
		}
		if action == "start" && strings.Contains(cmd, "--time") {
			t.Fatalf("docker start has unsupported timeout option: %q", cmd)
		}
		if action != "start" && !strings.Contains(cmd, "--time 10") {
			t.Fatalf("docker %s should bound stop grace period: %q", action, cmd)
		}
		if cmd, err := systemdActionCommand("momken-terminal-api", action); err != nil || !strings.HasPrefix(cmd, "systemctl --user "+action+" ") {
			t.Fatalf("systemd action %q: %q %v", action, cmd, err)
		}
	}
	for _, action := range []string{"rm", "kill", "enable", "disable", ""} {
		if _, err := dockerActionCommand("api", action); err == nil {
			t.Errorf("unsafe Docker action %q accepted", action)
		}
		if _, err := systemdActionCommand("api", action); err == nil {
			t.Errorf("unsafe systemd action %q accepted", action)
		}
	}
}

func TestSystemdActionsAreRestrictedToMomkenTerminalUserServices(t *testing.T) {
	for _, unit := range []string{"momken-terminal-api", "momken-terminal-agent.service"} {
		if _, err := systemdActionCommand(unit, "restart"); err != nil {
			t.Errorf("approved user service %q rejected: %v", unit, err)
		}
	}
	for _, unit := range []string{"ssh", "nginx", "momken-terminal-web", "docker.service"} {
		if _, err := systemdActionCommand(unit, "restart"); err == nil {
			t.Errorf("service outside the approved allowlist accepted: %q", unit)
		}
	}
}
