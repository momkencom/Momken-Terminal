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
	callback, err := m.hostKeyCallback()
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
