package agentprotocol

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const (
	MaxCommandBytes   = 16 * 1024
	MaxCommandTimeout = 60 * time.Second
)

func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func ValidateCommand(command string) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("command is required")
	}
	if len(command) > MaxCommandBytes {
		return errors.New("command exceeds 16 KiB")
	}
	if strings.ContainsRune(command, '\x00') {
		return errors.New("command contains a NUL byte")
	}
	return nil
}

func ClampTimeout(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return 15 * time.Second
	}
	if timeout > MaxCommandTimeout {
		return MaxCommandTimeout
	}
	return timeout
}
