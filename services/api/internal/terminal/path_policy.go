package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"
)

// ValidatePathWithinRoots resolves remote symlinks before applying an absolute-path allowlist.
// This compatibility helper validates on its own SFTP session. Operations that enforce
// an allowlist must use openAllowedSFTP so validation and use share one session.
func (m *Manager) ValidatePathWithinRoots(ctx context.Context, host HostConfig, requested string, allowedRoots []string) error {
	_, closeFn, _, err := m.openAllowedSFTP(ctx, host, requested, allowedRoots)
	if err != nil {
		return err
	}
	closeFn()
	return nil
}

// openAllowedSFTP validates and returns the same SFTP session for the caller's operation.
// This removes the previous cross-session validation/use gap, but SFTP still has no
// portable openat-style primitive, so concurrent symlink replacement remains possible.
func (m *Manager) openAllowedSFTP(ctx context.Context, host HostConfig, requested string, allowedRoots []string) (*sftp.Client, func(), string, error) {
	clean, err := NormalizeRemotePath(requested)
	if err != nil || clean == "." || !strings.HasPrefix(clean, "/") || clean != requested {
		return nil, nil, "", errors.New("remote path must be a clean absolute POSIX path")
	}
	if len(allowedRoots) == 0 {
		return nil, nil, "", errors.New("remote path is not allowed")
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return nil, nil, "", fmt.Errorf("could not verify remote path: %w", err)
	}
	if err := validatePathWithinRoots(client, clean, allowedRoots); err != nil {
		closeFn()
		return nil, nil, "", err
	}
	return client, closeFn, clean, nil
}

func validatePathWithinRoots(client *sftp.Client, clean string, allowedRoots []string) error {
	resolvedRequested, err := resolveSFTPPath(client, clean, true)
	if err != nil {
		return errors.New("remote path does not resolve to an accessible location")
	}
	for _, root := range allowedRoots {
		if root == "" || !strings.HasPrefix(root, "/") || path.Clean(root) != root {
			continue
		}
		resolvedRoot, rootErr := resolveSFTPPath(client, root, false)
		if rootErr != nil {
			continue
		}
		if resolvedRoot == "/" || resolvedRequested == resolvedRoot || strings.HasPrefix(resolvedRequested, strings.TrimSuffix(resolvedRoot, "/")+"/") {
			return nil
		}
	}
	return errors.New("MCP token is not allowed to access this resolved path")
}

// resolveSFTPPath follows each remote symlink explicitly because SFTP REALPATH
// implementations are not required to dereference symlinks consistently.
func resolveSFTPPath(client *sftp.Client, value string, allowMissingLeaf bool) (string, error) {
	current := path.Clean(value)
	for links := 0; links <= 40; links++ {
		parts := strings.Split(strings.TrimPrefix(current, "/"), "/")
		resolved := "/"
		restarted := false
		for i, part := range parts {
			if part == "" || part == "." {
				continue
			}
			candidate := path.Join(resolved, part)
			info, err := client.Lstat(candidate)
			if err != nil {
				if allowMissingLeaf && i == len(parts)-1 {
					return candidate, nil
				}
				return "", err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				target, err := client.ReadLink(candidate)
				if err != nil {
					return "", err
				}
				if !path.IsAbs(target) {
					target = path.Join(resolved, target)
				}
				remaining := parts[i+1:]
				current = path.Clean(path.Join(append([]string{target}, remaining...)...))
				restarted = true
				break
			}
			resolved = candidate
		}
		if !restarted {
			return resolved, nil
		}
	}
	return "", errors.New("too many remote symbolic links")
}
