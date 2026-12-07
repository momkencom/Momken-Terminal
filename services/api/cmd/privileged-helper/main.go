package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged/helper"
)

const defaultConfig = "/etc/momken-terminal/privileged-helper.json"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("momken-privileged-helper", flag.ContinueOnError)
	configPath := fs.String("config", defaultConfig, "root-owned helper configuration")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if os.Geteuid() != 0 {
		return errors.New("momken-privileged-helper must run as root")
	}
	if err := verifyRootConfig(*configPath); err != nil {
		return err
	}
	cfg, err := helper.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("load helper configuration: %w", err)
	}
	if err := verifyRootPrivateDir(cfg.StateDir); err != nil {
		return fmt.Errorf("verify helper state directory: %w", err)
	}
	if err := verifyRootAgentConfig(cfg.AgentConfigPath); err != nil {
		return fmt.Errorf("verify agent config path: %w", err)
	}
	envelope, err := helper.ReadEnvelope(os.Stdin)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := helper.Execute(ctx, envelope, cfg, helper.CommandRunner{})
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(output)
	if err == nil {
		_, err = os.Stdout.Write([]byte("\n"))
	}
	return err
}

func verifyRootConfig(path string) error {
	if strings.TrimSpace(path) != path || !filepath.IsAbs(path) {
		return errors.New("helper config path must be absolute and contain no surrounding whitespace")
	}
	if err := verifyRootDirectoryChain(filepath.Dir(path)); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return errors.New("helper config must be a regular root-only file with mode 0600")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return errors.New("helper config must be owned by root")
	}
	return nil
}

func verifyRootPrivateDir(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("state directory must be absolute")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	if err := verifyRootDirectoryChain(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || stat.Uid != 0 {
		return errors.New("state directory must be a root-owned real directory")
	}
	if err := os.Chmod(path, 0700); err != nil {
		return err
	}
	return nil
}

func verifyRootAgentConfig(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("agent config path must be absolute")
	}
	if err := verifyRootDirectoryChain(filepath.Dir(path)); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0022 != 0 {
		return errors.New("agent config must be a regular file not writable by group or other")
	}
	return nil
}

func verifyRootDirectoryChain(path string) error {
	current, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || stat.Uid != 0 || info.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("directory %s must be root-owned and not writable by group or other", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}
