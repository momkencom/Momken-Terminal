package agentfs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Entry struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	IsDir      bool      `json:"is_dir"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modified_at"`
}

func Resolve(root, requested string, allowMissing bool) (string, error) {
	if strings.TrimSpace(requested) == "" {
		requested = "."
	}
	if strings.ContainsRune(requested, 0) {
		return "", errors.New("path contains NUL")
	}
	for _, part := range strings.FieldsFunc(filepath.ToSlash(requested), func(r rune) bool { return r == '/' }) {
		if part == ".." {
			return "", errors.New("parent path traversal is not allowed")
		}
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", fmt.Errorf("invalid agent filesystem root: %w", err)
	}
	var target string
	if filepath.IsAbs(requested) {
		target = filepath.Clean(requested)
	} else {
		target = filepath.Join(rootReal, filepath.Clean(requested))
	}
	rel, err := filepath.Rel(rootReal, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path is outside the allowed root")
	}
	current := rootReal
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			current = filepath.Join(current, part)
			info, statErr := os.Lstat(current)
			if statErr != nil {
				if errors.Is(statErr, fs.ErrNotExist) && allowMissing {
					break
				}
				if errors.Is(statErr, fs.ErrNotExist) {
					continue
				}
				return "", statErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return "", errors.New("symbolic links are not allowed in agent file paths")
			}
		}
	}
	if !allowMissing {
		if _, err := os.Stat(target); err != nil {
			return "", err
		}
	}
	return target, nil
}

func List(root, requested string) ([]Entry, error) {
	dir, err := Resolve(root, requested, false)
	if err != nil {
		return nil, err
	}
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return nil, err
	}
	absolutePaths := filepath.IsAbs(requested)
	out := make([]Entry, 0, len(items))
	for _, item := range items {
		if item.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := item.Info()
		if err != nil {
			return nil, err
		}
		fullPath := filepath.Join(dir, item.Name())
		entryPath := fullPath
		if !absolutePaths {
			entryPath, err = filepath.Rel(rootReal, fullPath)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, Entry{Name: item.Name(), Path: entryPath, IsDir: info.IsDir(), Size: info.Size(), ModifiedAt: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func Read(root, requested string, max int64) ([]byte, string, error) {
	file, err := Resolve(root, requested, false)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", errors.New("path is not a regular file")
	}
	if max > 0 && info.Size() > max {
		return nil, "", fmt.Errorf("file exceeds %d byte limit", max)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:]), nil
}

func Write(root, requested, expectedHash string, data []byte, max int64) (string, string, error) {
	if max > 0 && int64(len(data)) > max {
		return "", "", fmt.Errorf("file exceeds %d byte limit", max)
	}
	file, err := Resolve(root, requested, true)
	if err != nil {
		return "", "", err
	}
	if info, e := os.Lstat(file); e == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", "", errors.New("target is not a regular file")
		}
		old, e := os.ReadFile(file)
		if e != nil {
			return "", "", e
		}
		sum := sha256.Sum256(old)
		if expectedHash == "" || !strings.EqualFold(expectedHash, hex.EncodeToString(sum[:])) {
			return "", "", errors.New("file changed on the device; reload before saving")
		}
		backup := file + ".momken-backup-" + time.Now().UTC().Format("20060102T150405.000000000")
		if e = os.WriteFile(backup, old, 0600); e != nil {
			return "", "", e
		}
		if e = atomicWrite(file, data, info.Mode().Perm()); e != nil {
			return "", "", e
		}
		sum = sha256.Sum256(data)
		return hex.EncodeToString(sum[:]), backup, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return "", "", e
	} else if expectedHash != "" {
		return "", "", errors.New("file does not exist; reload before saving")
	}
	if err = atomicWrite(file, data, 0600); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), "", nil
}

func Mkdir(root, requested string) error {
	p, e := Resolve(root, requested, true)
	if e != nil {
		return e
	}
	return os.Mkdir(p, 0700)
}
func Delete(root, requested string) error {
	p, e := Resolve(root, requested, false)
	if e != nil {
		return e
	}
	rootAbs, e := filepath.Abs(root)
	if e != nil {
		return e
	}
	rootReal, e := filepath.EvalSymlinks(rootAbs)
	if e != nil {
		return fmt.Errorf("invalid agent filesystem root: %w", e)
	}
	if p == rootReal {
		return errors.New("cannot delete filesystem root")
	}
	return os.Remove(p)
}
func Rename(root, from, to string) error {
	a, e := Resolve(root, from, false)
	if e != nil {
		return e
	}
	b, e := Resolve(root, to, true)
	if e != nil {
		return e
	}
	if _, e = os.Lstat(b); e == nil {
		return errors.New("destination already exists")
	}
	if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	return os.Rename(a, b)
}

func atomicWrite(target string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(target), ".momken-agent-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, target)
}
