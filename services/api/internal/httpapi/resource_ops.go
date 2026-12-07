package httpapi

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var dockerResourcePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
var systemdUnitPattern = regexp.MustCompile(`^[A-Za-z0-9:_.@-]{1,180}(\.service)?$`)

func validateDockerResource(value string) error {
	if !dockerResourcePattern.MatchString(value) {
		return fmt.Errorf("invalid Docker container ID or name")
	}
	return nil
}

func normalizeSystemdUnit(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !systemdUnitPattern.MatchString(value) || value == ".service" {
		return "", fmt.Errorf("invalid systemd service unit")
	}
	if !strings.HasSuffix(value, ".service") {
		value += ".service"
	}
	return value, nil
}

func normalizeLogTail(value int) (int, error) {
	if value == 0 {
		return 100, nil
	}
	if value < 1 || value > 300 {
		return 0, fmt.Errorf("log tail must be between 1 and 300 lines")
	}
	return value, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func dockerInspectCommand(resource string) (string, error) {
	if err := validateDockerResource(resource); err != nil {
		return "", err
	}
	return "docker inspect --format '{{.Id}}|{{.Name}}|{{.Config.Image}}|{{.State.Status}}|{{.State.Running}}|{{.RestartCount}}' -- " + shellQuote(resource), nil
}

func dockerLogsCommand(resource string, tail int) (string, error) {
	if err := validateDockerResource(resource); err != nil {
		return "", err
	}
	n, err := normalizeLogTail(tail)
	if err != nil {
		return "", err
	}
	return "docker logs --timestamps --tail " + strconv.Itoa(n) + " -- " + shellQuote(resource) + " 2>&1", nil
}

func validateMomkenTerminalUserUnit(unit string) (string, error) {
	normalized, err := normalizeSystemdUnit(unit)
	if err != nil {
		return "", err
	}
	switch normalized {
	case "momken-terminal-api.service", "momken-terminal-agent.service":
		return normalized, nil
	default:
		return "", fmt.Errorf("systemd service is outside the approved Momken Terminal user-service allowlist")
	}
}

func systemdShowCommand(unit string) (string, error) {
	normalized, err := validateMomkenTerminalUserUnit(unit)
	if err != nil {
		return "", err
	}
	return "systemctl --user show --no-pager --property=Id,Description,LoadState,ActiveState,SubState,UnitFileState,FragmentPath " + shellQuote(normalized), nil
}

func systemdLogsCommand(unit string, tail int) (string, error) {
	normalized, err := validateMomkenTerminalUserUnit(unit)
	if err != nil {
		return "", err
	}
	n, err := normalizeLogTail(tail)
	if err != nil {
		return "", err
	}
	return "journalctl --user -u " + shellQuote(normalized) + " -n " + strconv.Itoa(n) + " --no-pager -o short-iso 2>&1", nil
}

func dockerActionCommand(resource, action string) (string, error) {
	if err := validateDockerResource(resource); err != nil {
		return "", err
	}
	if action != "start" && action != "stop" && action != "restart" {
		return "", fmt.Errorf("unsupported Docker action")
	}
	if action == "start" {
		return "docker start -- " + shellQuote(resource), nil
	}
	return "docker " + action + " --time 10 -- " + shellQuote(resource), nil
}

func systemdActionCommand(unit, action string) (string, error) {
	normalized, err := validateMomkenTerminalUserUnit(unit)
	if err != nil {
		return "", err
	}
	if action != "start" && action != "stop" && action != "restart" {
		return "", fmt.Errorf("unsupported systemd action")
	}
	return "systemctl --user " + action + " --no-block " + shellQuote(normalized), nil
}
