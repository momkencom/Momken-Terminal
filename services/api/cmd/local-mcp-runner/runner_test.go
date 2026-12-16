package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateRequestRejectsShellAndUnapprovedExecutables(t *testing.T) {
	roots := []string{"/usr/local/lib/momken-mcp"}
	working := []string{"/var/lib/momken-mcp"}
	tests := []struct {
		name string
		req  runnerRequest
	}{
		{name: "shell", req: runnerRequest{ID: "case", Command: "/bin/sh", Operation: "tools/list"}},
		{name: "outside root", req: runnerRequest{ID: "case", Command: "/usr/bin/python3", Operation: "tools/list"}},
		{name: "relative", req: runnerRequest{ID: "case", Command: "server", Operation: "tools/list"}},
		{name: "unclean", req: runnerRequest{ID: "case", Command: "/usr/local/lib/momken-mcp/../evil", Operation: "tools/list"}},
		{name: "invalid operation", req: runnerRequest{ID: "case", Command: "/usr/local/lib/momken-mcp/server", Operation: "initialize"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateRunnerRequest(tt.req, roots, working); err == nil {
				t.Fatal("expected request to be rejected")
			}
		})
	}
}

func TestValidateRequestAllowsOnlyBoundedStdioOperations(t *testing.T) {
	req := runnerRequest{
		ID:               "valid",
		Command:          "/usr/local/lib/momken-mcp/server",
		WorkingDirectory: "/var/lib/momken-mcp",
		Args:             []string{"--stdio"},
		Environment:      map[string]string{"MODE": "safe"},
		Operation:        "tools/list",
		TimeoutSeconds:   30,
	}
	if err := validateRunnerRequest(req, []string{"/usr/local/lib/momken-mcp"}, []string{"/var/lib/momken-mcp"}); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}

func TestValidateRequestRejectsOversizedAndUnsafeEnvironment(t *testing.T) {
	base := runnerRequest{ID: "base", Command: "/usr/local/lib/momken-mcp/server", Operation: "tools/list"}
	base.Args = make([]string, maxRunnerArgs+1)
	if err := validateRunnerRequest(base, []string{"/usr/local/lib/momken-mcp"}, nil); err == nil {
		t.Fatal("expected too many arguments to be rejected")
	}
	base.Args = nil
	base.Environment = map[string]string{"LD_PRELOAD": "/tmp/evil.so"}
	if err := validateRunnerRequest(base, []string{"/usr/local/lib/momken-mcp"}, nil); err == nil {
		t.Fatal("expected loader environment variable to be rejected")
	}
}

func TestSocketPathMustBeAbsoluteAndPrivate(t *testing.T) {
	if err := validateSocketPath("relative.sock"); err == nil {
		t.Fatal("expected relative socket path to be rejected")
	}
	if err := validateSocketPath(filepath.Join(t.TempDir(), "runner.sock")); err != nil {
		t.Fatalf("valid socket path rejected: %v", err)
	}
	if !errors.Is(validateSocketPath("/"), errUnsafeSocketPath) {
		t.Fatal("filesystem root must be rejected")
	}
}

func TestAuthorizePeerChecksKernelCredentials(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "peer.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := authorizePeer(server, uint(os.Getuid())); err != nil {
		t.Fatalf("current process peer should be authorized: %v", err)
	}
	if err := authorizePeer(server, uint(os.Getuid()+1)); err == nil {
		t.Fatal("peer with a different UID must be rejected")
	}
}

func TestRunnerAcceptsOnlyELFBinariesNotExecutableScripts(t *testing.T) {
	script := filepath.Join(t.TempDir(), "server")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho unsafe\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if isELFExecutable(script) {
		t.Fatal("executable scripts must not be accepted")
	}
	binary := filepath.Join(t.TempDir(), "server.elf")
	if err := os.WriteFile(binary, []byte{0x7f, 'E', 'L', 'F', 0, 0, 0, 0}, 0700); err != nil {
		t.Fatal(err)
	}
	if !isELFExecutable(binary) {
		t.Fatal("ELF executable should be accepted")
	}
}

func TestRunnerConfigRequiresPeerUIDAndSocketGID(t *testing.T) {
	cfg := runnerConfig{peerUID: 1001, socketGID: 0, concurrency: 4, executableRoots: []string{"/usr/local/lib/momken-mcp"}, workingRoots: []string{"/var/lib/momken-mcp"}}
	if err := validateRunnerConfig(cfg); err == nil {
		t.Fatal("runner must refuse to start without an explicit socket group")
	}
	cfg.socketGID = 1002
	if err := validateRunnerConfig(cfg); err != nil {
		t.Fatalf("valid runner config rejected: %v", err)
	}
}
