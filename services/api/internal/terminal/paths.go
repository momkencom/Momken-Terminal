package terminal

import (
	"errors"
	"path"
	"strings"
)

// NormalizeRemotePath canonicalizes a POSIX remote path without interpreting it locally.
func NormalizeRemotePath(value string) (string, error) {
	if strings.ContainsRune(value, '\x00') {
		return "", errors.New("remote path contains a NUL byte")
	}
	if value == "" {
		return ".", nil
	}
	return path.Clean(value), nil
}
