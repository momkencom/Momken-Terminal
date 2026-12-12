package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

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
	flags := flag.NewFlagSet("momken-privileged-broker", flag.ContinueOnError)
	configPath := flags.String("config", defaultConfig, "root-owned helper trust configuration")
	socketPath := flags.String("socket", "/run/momken-terminal/privileged.sock", "local Unix socket path")
	agentUID := flags.Uint("agent-uid", 0, "exact unprivileged Agent UID allowed to connect")
	socketGID := flags.Int("socket-gid", -1, "group owning the broker socket")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if os.Geteuid() != 0 {
		return errors.New("momken-privileged-broker must run as root")
	}
	if err := verifyConfig(*configPath); err != nil {
		return err
	}
	if err := verifyRootDirectoryChain(filepath.Dir(*socketPath)); err != nil {
		return fmt.Errorf("verify broker socket directory: %w", err)
	}
	cfg, err := helper.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("load helper trust configuration: %w", err)
	}
	if *agentUID == 0 || *agentUID > uint(^uint32(0)) || *socketGID < 0 {
		return errors.New("an exact non-root Agent UID and socket group are required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return helper.ServeUnix(ctx, helper.BrokerOptions{SocketPath: *socketPath, AgentUID: uint32(*agentUID), SocketGID: *socketGID}, cfg, helper.CommandRunner{})
}

func verifyConfig(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("helper config path must be absolute and clean")
	}
	if err := verifyRootDirectoryChain(filepath.Dir(path)); err != nil {
		return fmt.Errorf("helper config directory: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0600 || stat.Uid != 0 {
		return errors.New("helper config must be a root-owned regular file with mode 0600")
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
