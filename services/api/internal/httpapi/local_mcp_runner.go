package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/localmcprunner"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

func (h *Handler) runTerminalHostLocalMCP(ctx context.Context, serverID, command, argsCiphertext, workingDirectory, environmentCiphertext, operation, toolName string, arguments map[string]any) (string, error) {
	socket := os.Getenv("LOCAL_MCP_RUNNER_SOCKET")
	if socket == "" {
		return "", errors.New("terminal-host MCP runner is not configured")
	}
	args, err := decryptLocalMCPArgs(h.encryptionKey, argsCiphertext)
	if err != nil {
		return "", errors.New("could not decrypt terminal-host MCP arguments")
	}
	defer clear(args)
	envBytes, err := secretbox.DecryptBytes(h.encryptionKey, environmentCiphertext)
	if err != nil {
		return "", errors.New("could not decrypt terminal-host MCP environment")
	}
	defer clear(envBytes)
	var environment map[string]string
	if err := json.Unmarshal(envBytes, &environment); err != nil {
		return "", errors.New("terminal-host MCP environment is invalid")
	}
	defer clear(environment)
	for key := range environment {
		defer func(k string) { environment[k] = "" }(key)
	}
	timeout := 30
	requestID := serverID + "-" + time.Now().UTC().Format("20060102T150405.000000000")
	result, err := localmcprunner.Call(ctx, socket, localmcprunner.Request{
		ID: requestID, Command: command, Args: args, WorkingDirectory: workingDirectory,
		Environment: environment, Operation: operation, ToolName: toolName,
		Arguments: arguments, TimeoutSeconds: timeout,
	})
	if err != nil {
		return "", err
	}
	return string(result), nil
}

func hostLocalMCPRunnerConfigured() bool {
	socket := os.Getenv("LOCAL_MCP_RUNNER_SOCKET")
	if socket == "" || !filepath.IsAbs(socket) {
		return false
	}
	info, err := os.Stat(socket)
	return err == nil && info.Mode()&os.ModeSocket != 0
}
