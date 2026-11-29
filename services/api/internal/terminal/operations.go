package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const MaxRemoteDownload = 25 << 20

func ValidateRemoteName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return errors.New("invalid remote file name")
	}
	return nil
}

func JoinRemotePath(parent, name string) (string, error) {
	if err := ValidateRemoteName(name); err != nil {
		return "", err
	}
	clean, err := NormalizeRemotePath(parent)
	if err != nil {
		return "", err
	}
	return path.Join(clean, name), nil
}

func (m *Manager) openSFTP(ctx context.Context, host HostConfig) (*sftp.Client, func(), error) {
	if host.Hostname == "" || host.Username == "" || host.Port < 1 || host.Port > 65535 {
		return nil, nil, errors.New("invalid SSH host configuration")
	}
	callback, err := m.hostKeyCallback(host.TrustedHostKey)
	if err != nil {
		return nil, nil, err
	}
	auth, agentConn, err := sshAuth(host)
	if err != nil {
		return nil, nil, err
	}
	address := net.JoinHostPort(host.Hostname, strconv.Itoa(host.Port))
	conn, err := (&net.Dialer{Timeout: m.timeout}).DialContext(ctx, "tcp", address)
	if err != nil {
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, nil, fmt.Errorf("SSH connection failed: %w", err)
	}
	sshConn, channels, requests, err := ssh.NewClientConn(conn, address, &ssh.ClientConfig{User: host.Username, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: callback, Timeout: m.timeout})
	if err != nil {
		_ = conn.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, nil, fmt.Errorf("SSH handshake failed: %w", err)
	}
	client := ssh.NewClient(sshConn, channels, requests)
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
		return nil, nil, fmt.Errorf("could not open SFTP subsystem: %w", err)
	}
	cleanup := func() {
		_ = sftpClient.Close()
		_ = client.Close()
		if agentConn != nil {
			_ = agentConn.Close()
		}
	}
	return sftpClient, cleanup, nil
}

func (m *Manager) MakeDirectory(ctx context.Context, host HostConfig, remotePath string) error {
	clean, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return err
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return err
	}
	defer closeFn()
	return client.Mkdir(clean)
}
func (m *Manager) RenameFile(ctx context.Context, host HostConfig, oldPath, newPath string) error {
	oldClean, err := NormalizeRemotePath(oldPath)
	if err != nil {
		return err
	}
	newClean, err := NormalizeRemotePath(newPath)
	if err != nil {
		return err
	}
	if oldClean == "." || newClean == "." {
		return errors.New("cannot rename the remote root")
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return err
	}
	defer closeFn()
	if _, err := client.Stat(newClean); err == nil {
		return errors.New("destination already exists")
	}
	return client.Rename(oldClean, newClean)
}
func (m *Manager) DeleteFile(ctx context.Context, host HostConfig, remotePath string) error {
	clean, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return err
	}
	if clean == "." || clean == "/" {
		return errors.New("cannot delete the remote root")
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return err
	}
	defer closeFn()
	info, err := client.Stat(clean)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return client.RemoveDirectory(clean)
	}
	return client.Remove(clean)
}
func (m *Manager) UploadFile(ctx context.Context, host HostConfig, remotePath string, source io.Reader) error {
	clean, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return err
	}
	if clean == "." || clean == "/" {
		return errors.New("a file name is required")
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return err
	}
	defer closeFn()
	file, err := client.OpenFile(clean, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return fmt.Errorf("could not create remote file: %w", err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(source, (100<<20)+1))
	closeErr := file.Close()
	if copyErr != nil {
		_ = client.Remove(clean)
		return copyErr
	}
	if closeErr != nil {
		_ = client.Remove(clean)
		return closeErr
	}
	if written > 100<<20 {
		_ = client.Remove(clean)
		return errors.New("upload exceeds the 100 MiB limit")
	}
	return nil
}
func (m *Manager) DownloadFile(ctx context.Context, host HostConfig, remotePath string) ([]byte, string, error) {
	clean, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return nil, "", err
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return nil, "", err
	}
	defer closeFn()
	file, err := client.Open(clean)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, "", err
	}
	if info.IsDir() {
		return nil, "", errors.New("cannot download a directory")
	}
	if info.Size() > MaxRemoteDownload {
		return nil, "", fmt.Errorf("file exceeds the %d MiB download limit", MaxRemoteDownload>>20)
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxRemoteDownload+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > MaxRemoteDownload {
		return nil, "", errors.New("file exceeds the download limit")
	}
	return data, path.Base(clean), nil
}

// AppendAuthorizedKey validates a public key and appends it only when its key
// material is not already present in authorized_keys.
func AppendAuthorizedKey(existing, publicKey string) ([]byte, bool, error) {
	parsed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(publicKey)))
	if err != nil {
		return nil, false, errors.New("invalid SSH public key")
	}
	wanted := string(parsed.Marshal())
	for rest := []byte(existing); len(rest) > 0; {
		line := rest
		if index := strings.IndexByte(string(rest), '\n'); index >= 0 {
			line, rest = rest[:index], rest[index+1:]
		} else {
			rest = nil
		}
		candidate, _, _, next, parseErr := ssh.ParseAuthorizedKey(line)
		if parseErr == nil && string(candidate.Marshal()) == wanted {
			return []byte(existing), false, nil
		}
		if len(line) == 0 {
			continue
		}
		_ = next
	}
	updated := []byte(existing)
	if len(updated) > 0 && updated[len(updated)-1] != '\n' {
		updated = append(updated, '\n')
	}
	updated = append(updated, []byte(strings.TrimSpace(publicKey)+"\n")...)
	return updated, true, nil
}

// InstallAuthorizedKey installs one public key into the authenticated user's
// ~/.ssh/authorized_keys. Existing content is backed up before replacement.
func (m *Manager) InstallAuthorizedKey(ctx context.Context, host HostConfig, publicKey string) (bool, string, error) {
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return false, "", err
	}
	defer closeFn()
	home, err := client.Getwd()
	if err != nil || home == "" {
		return false, "", errors.New("could not resolve remote home directory")
	}
	sshDir := path.Join(home, ".ssh")
	if err := client.MkdirAll(sshDir); err != nil {
		return false, "", fmt.Errorf("could not create remote .ssh directory: %w", err)
	}
	if err := client.Chmod(sshDir, 0700); err != nil {
		return false, "", fmt.Errorf("could not secure remote .ssh directory: %w", err)
	}
	authorizedPath := path.Join(sshDir, "authorized_keys")
	var existing []byte
	if file, openErr := client.Open(authorizedPath); openErr == nil {
		info, statErr := file.Stat()
		if statErr != nil {
			_ = file.Close()
			return false, "", statErr
		}
		if info.Size() > 1<<20 {
			_ = file.Close()
			return false, "", errors.New("remote authorized_keys exceeds the 1 MiB safety limit")
		}
		existing, err = io.ReadAll(io.LimitReader(file, (1<<20)+1))
		_ = file.Close()
		if err != nil {
			return false, "", err
		}
	} else if !os.IsNotExist(openErr) {
		return false, "", fmt.Errorf("could not read remote authorized_keys: %w", openErr)
	}
	updated, added, err := AppendAuthorizedKey(string(existing), publicKey)
	if err != nil {
		return false, "", err
	}
	if !added {
		return false, "", nil
	}
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	backupPath := ""
	if len(existing) > 0 {
		backupPath = path.Join(sshDir, "authorized_keys.momken-backup-"+stamp)
		backup, createErr := client.OpenFile(backupPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if createErr != nil {
			return false, "", fmt.Errorf("could not create authorized_keys backup: %w", createErr)
		}
		if _, err = backup.Write(existing); err == nil {
			err = backup.Chmod(0600)
		}
		closeErr := backup.Close()
		if err != nil {
			_ = client.Remove(backupPath)
			return false, "", fmt.Errorf("could not write authorized_keys backup: %w", err)
		}
		if closeErr != nil {
			_ = client.Remove(backupPath)
			return false, "", closeErr
		}
	}
	tempPath := path.Join(sshDir, ".authorized_keys.momken-"+stamp)
	temp, err := client.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return false, "", fmt.Errorf("could not create temporary authorized_keys: %w", err)
	}
	if _, err = temp.Write(updated); err == nil {
		err = temp.Chmod(0600)
	}
	closeErr := temp.Close()
	if err != nil {
		_ = client.Remove(tempPath)
		return false, "", err
	}
	if closeErr != nil {
		_ = client.Remove(tempPath)
		return false, "", closeErr
	}
	if err := client.PosixRename(tempPath, authorizedPath); err != nil {
		// Some SFTP servers do not implement the POSIX rename extension.
		// Fall back to a guarded remove/rename, restoring the original on failure.
		if len(existing) > 0 {
			if removeErr := client.Remove(authorizedPath); removeErr != nil {
				_ = client.Remove(tempPath)
				return false, backupPath, fmt.Errorf("could not replace authorized_keys; backup retained at %s: %w", backupPath, removeErr)
			}
		}
		if renameErr := client.Rename(tempPath, authorizedPath); renameErr != nil {
			_ = client.Remove(tempPath)
			if len(existing) > 0 {
				restore, restoreErr := client.OpenFile(authorizedPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
				if restoreErr == nil {
					_, restoreErr = restore.Write(existing)
					closeErr := restore.Close()
					if restoreErr == nil {
						restoreErr = closeErr
					}
				}
				if restoreErr != nil {
					return false, backupPath, fmt.Errorf("replacement failed and original restore failed; backup retained at %s: %v (restore: %w)", backupPath, renameErr, restoreErr)
				}
			}
			return false, backupPath, fmt.Errorf("could not install authorized_keys; backup retained at %s: %w", backupPath, renameErr)
		}
	}
	return true, backupPath, nil
}
