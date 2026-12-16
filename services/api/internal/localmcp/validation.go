package localmcp

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
)

type Target string

const (
	TargetDevice       Target = "device"
	TargetTerminalHost Target = "terminal_host"

	MaxArgs             = 64
	MaxArgBytes         = 64 * 1024
	MaxEnvEntries       = 64
	MaxEnvValueBytes    = 16 * 1024
	MaxEnvironmentBytes = 256 * 1024
)

type Definition struct {
	Target           Target
	HostID           string
	Command          string
	Args             []string
	WorkingDirectory string
	Environment      map[string]string
}

// ValidateDefinition checks structural safety. Executable and directory allowlists,
// owner/host binding and runtime policy must still be enforced by the caller.
func ValidateDefinition(d Definition) error {
	switch d.Target {
	case TargetDevice:
		if strings.TrimSpace(d.HostID) == "" {
			return errors.New("device target requires host_id")
		}
	case TargetTerminalHost:
		if strings.TrimSpace(d.HostID) != "" {
			return errors.New("terminal_host target must not include host_id")
		}
	default:
		return errors.New("target must be device or terminal_host")
	}
	if !filepath.IsAbs(d.Command) || filepath.Clean(d.Command) != d.Command {
		return errors.New("command must be an absolute, clean executable path")
	}
	switch strings.ToLower(filepath.Base(d.Command)) {
	case "sh", "bash", "dash", "zsh", "fish", "csh", "tcsh", "cmd.exe", "powershell.exe", "pwsh":
		return errors.New("shell executables are not allowed")
	}
	if len(d.Args) > MaxArgs {
		return errors.New("too many arguments")
	}
	for _, arg := range d.Args {
		if len(arg) > MaxArgBytes {
			return errors.New("argument exceeds size limit")
		}
		if strings.IndexByte(arg, 0) >= 0 {
			return errors.New("argument contains NUL")
		}
	}
	if d.WorkingDirectory != "" && (!filepath.IsAbs(d.WorkingDirectory) || filepath.Clean(d.WorkingDirectory) != d.WorkingDirectory) {
		return errors.New("working_directory must be an absolute, clean path")
	}
	if len(d.Environment) > MaxEnvEntries {
		return errors.New("too many environment variables")
	}
	total := 0
	for key, value := range d.Environment {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.HasPrefix(key, "LD_") || strings.HasPrefix(key, "DYLD_") {
			return errors.New("invalid or restricted environment variable name")
		}
		for _, r := range key {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				return errors.New("invalid environment variable name")
			}
		}
		if len(value) > MaxEnvValueBytes || strings.IndexByte(value, 0) >= 0 {
			return errors.New("environment value exceeds limit or contains NUL")
		}
		total += len(key) + len(value)
	}
	if total > MaxEnvironmentBytes {
		return errors.New("environment exceeds total size limit")
	}
	return nil
}
