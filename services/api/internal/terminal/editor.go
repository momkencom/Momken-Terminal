package terminal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const MaxEditableFile = 2 << 20

func ValidateEditableText(data []byte) error {
	if len(data) > MaxEditableFile {
		return fmt.Errorf("text file exceeds the %d MiB editor limit", MaxEditableFile>>20)
	}
	if !utf8.Valid(data) {
		return errors.New("file is not valid UTF-8 text")
	}
	if strings.IndexByte(string(data), 0) >= 0 {
		return errors.New("binary files cannot be opened in the text editor")
	}
	return nil
}

func contentHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func readEditable(client *sftp.Client, clean string) ([]byte, error) {
	f, err := client.Open(clean)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("only regular files can be edited")
	}
	if info.Size() > MaxEditableFile {
		return nil, fmt.Errorf("text file exceeds the %d MiB editor limit", MaxEditableFile>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxEditableFile+1))
	if err != nil {
		return nil, err
	}
	if err := ValidateEditableText(data); err != nil {
		return nil, err
	}
	return data, nil
}

func (m *Manager) ReadTextFile(ctx context.Context, host HostConfig, remotePath string) ([]byte, string, error) {
	clean, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return nil, "", err
	}
	if clean == "." || clean == "/" {
		return nil, "", errors.New("a file path is required")
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return nil, "", err
	}
	defer closeFn()
	return readTextFileOnSFTP(client, clean)
}

// ReadTextFileWithinRoots validates and reads through the same SFTP session.
func (m *Manager) ReadTextFileWithinRoots(ctx context.Context, host HostConfig, remotePath string, allowedRoots []string) ([]byte, string, error) {
	client, closeFn, clean, err := m.openAllowedSFTP(ctx, host, remotePath, allowedRoots)
	if err != nil {
		return nil, "", err
	}
	defer closeFn()
	return readTextFileOnSFTP(client, clean)
}

func readTextFileOnSFTP(client *sftp.Client, clean string) ([]byte, string, error) {
	data, err := readEditable(client, clean)
	if err != nil {
		return nil, "", err
	}
	return data, contentHash(data), nil
}

func (m *Manager) SaveTextFile(ctx context.Context, host HostConfig, remotePath, expectedHash string, data []byte) (string, string, error) {
	clean, err := NormalizeRemotePath(remotePath)
	if err != nil {
		return "", "", err
	}
	if clean == "." || clean == "/" {
		return "", "", errors.New("a file path is required")
	}
	if err := ValidateEditableText(data); err != nil {
		return "", "", err
	}
	if len(expectedHash) != 64 {
		return "", "", errors.New("a valid file version is required")
	}
	client, closeFn, err := m.openSFTP(ctx, host)
	if err != nil {
		return "", "", err
	}
	defer closeFn()
	return saveTextFileOnSFTP(client, clean, expectedHash, data)
}

// SaveTextFileWithinRoots validates and writes through the same SFTP session.
func (m *Manager) SaveTextFileWithinRoots(ctx context.Context, host HostConfig, remotePath, expectedHash string, data []byte, allowedRoots []string) (string, string, error) {
	client, closeFn, clean, err := m.openAllowedSFTP(ctx, host, remotePath, allowedRoots)
	if err != nil {
		return "", "", err
	}
	defer closeFn()
	return saveTextFileOnSFTP(client, clean, expectedHash, data)
}

func saveTextFileOnSFTP(client *sftp.Client, clean, expectedHash string, data []byte) (string, string, error) {
	if err := ValidateEditableText(data); err != nil {
		return "", "", err
	}
	if len(expectedHash) != 64 {
		return "", "", errors.New("a valid file version is required")
	}
	current, err := readEditable(client, clean)
	if err != nil {
		return "", "", err
	}
	if contentHash(current) != expectedHash {
		return "", "", errors.New("file changed on the server; reload it before saving")
	}
	dir, base := path.Dir(clean), path.Base(clean)
	backupDir := path.Join(dir, ".momken-backups")
	if err := client.Mkdir(backupDir); err != nil {
		if st, statErr := client.Stat(backupDir); statErr != nil || !st.IsDir() {
			return "", "", fmt.Errorf("could not create backup directory: %w", err)
		}
	}
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	backup := path.Join(backupDir, base+"."+stamp+".bak")
	temp := path.Join(dir, "."+base+".momken-"+strings.ReplaceAll(stamp, ":", "")+".tmp")
	f, err := client.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", "", fmt.Errorf("could not create temporary file: %w", err)
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = client.Remove(temp)
		return "", "", writeErr
	}
	if closeErr != nil {
		_ = client.Remove(temp)
		return "", "", closeErr
	}
	if err := client.Rename(clean, backup); err != nil {
		_ = client.Remove(temp)
		return "", "", fmt.Errorf("could not create safety backup: %w", err)
	}
	if err := client.Rename(temp, clean); err != nil {
		_ = client.Rename(backup, clean)
		_ = client.Remove(temp)
		return "", "", fmt.Errorf("save failed; original file restore attempted: %w", err)
	}
	return contentHash(data), backup, nil
}
