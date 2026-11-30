package httpapi

import (
	"strings"
	"testing"
)

func TestDockerResourceCommandsRejectShellInjection(t *testing.T) {
	for _, value := range []string{";id", "container $(id)", "a/b", "", "x' ; id"} {
		if _, err := dockerInspectCommand(value); err == nil { t.Errorf("inspect accepted unsafe resource %q", value) }
		if _, err := dockerLogsCommand(value, 10); err == nil { t.Errorf("logs accepted unsafe resource %q", value) }
	}
}

func TestDockerCommandsQuoteValidResourceAndBoundLogs(t *testing.T) {
	cmd, err := dockerInspectCommand("momken-api_1")
	if err != nil || !strings.HasSuffix(cmd, "'momken-api_1'") { t.Fatalf("unexpected inspect command %q, %v", cmd, err) }
	cmd, err = dockerLogsCommand("api", 300)
	if err != nil || !strings.Contains(cmd, "--tail 300") { t.Fatalf("unexpected logs command %q, %v", cmd, err) }
	if _, err := dockerLogsCommand("api", 301); err == nil { t.Fatal("unbounded log tail accepted") }
}

func TestSystemdCommandsNormalizeAndRejectUnsafeUnits(t *testing.T) {
	cmd, err := systemdShowCommand("momken-terminal-api")
	if err != nil || !strings.HasSuffix(cmd, "'momken-terminal-api.service'") { t.Fatalf("unexpected show command %q, %v", cmd, err) }
	if _, err := systemdLogsCommand("bad;id", 50); err == nil { t.Fatal("unsafe unit accepted") }
	if _, err := systemdLogsCommand("api.service", -1); err == nil { t.Fatal("negative tail accepted") }
}

func TestDockerAndSystemdActionsAreAllowlisted(t *testing.T) {
	for _, action := range []string{"start", "stop", "restart"} {
		if cmd, err := dockerActionCommand("momken-api", action); err != nil || !strings.HasPrefix(cmd, "docker "+action+" ") { t.Fatalf("docker action %q: %q %v", action, cmd, err) }
		if cmd, err := systemdActionCommand("momken-terminal-api", action); err != nil || !strings.HasPrefix(cmd, "systemctl "+action+" ") { t.Fatalf("systemd action %q: %q %v", action, cmd, err) }
	}
	for _, action := range []string{"rm", "kill", "enable", "disable", ""} {
		if _, err := dockerActionCommand("api", action); err == nil { t.Errorf("unsafe Docker action %q accepted", action) }
		if _, err := systemdActionCommand("api", action); err == nil { t.Errorf("unsafe systemd action %q accepted", action) }
	}
}
