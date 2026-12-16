package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalMCPRejectsInvalidProcessDefinitions(t *testing.T) {
	cases := []localMCPTaskPayload{
		{Command: "server", Operation: "tools/list"},
		{Command: "/bin/sh", Args: []string{"-c", "id"}, Operation: "tools/list"},
		{Command: "/usr/bin/server", Args: []string{"bad\x00arg"}, Operation: "tools/list"},
		{Command: "/usr/bin/server", Operation: "unknown"},
		{Command: "/usr/bin/server", Operation: "tools/call"},
	}
	for i, input := range cases {
		if err := validateLocalMCPTask(input); err == nil {
			t.Errorf("case %d unexpectedly passed validation", i)
		}
	}
}

func TestLocalMCPTaskPayloadBounds(t *testing.T) {
	input := localMCPTaskPayload{Command: "/usr/bin/server", Operation: "tools/list", Args: make([]string, localMCPMaxArgs+1)}
	if err := validateLocalMCPTask(input); err == nil {
		t.Fatal("too many args accepted")
	}
	input = localMCPTaskPayload{Command: "/usr/bin/server", Operation: "tools/list", Environment: map[string]string{"TOKEN": strings.Repeat("x", localMCPMaxEnvValue+1)}}
	if err := validateLocalMCPTask(input); err == nil {
		t.Fatal("oversized environment value accepted")
	}
}

func TestLocalMCPCallUsesStdioWithoutShell(t *testing.T) {
	if os.Getenv("MOMKEN_LOCAL_MCP_HELPER") == "1" {
		localMCPTestServer()
		return
	}
	root := t.TempDir()
	workingRoot := filepath.Join(root, "work")
	if err := os.Mkdir(workingRoot, 0700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "agent-test-helper")
	binary, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(executable, binary, 0700); err != nil {
		t.Fatal(err)
	}
	payload := localMCPTaskPayload{
		Command:          executable,
		WorkingDirectory: workingRoot,
		Args:             []string{"-test.run=TestLocalMCPCallUsesStdioWithoutShell"},
		Environment:      map[string]string{"MOMKEN_LOCAL_MCP_HELPER": "1"},
		Operation:        "tools/call",
		ToolName:         "echo",
		Arguments:        map[string]any{"message": "hello"},
	}
	cfg := config{LocalMCPExecutableRoots: []string{root}, LocalMCPWorkingDirectoryRoots: []string{workingRoot}}
	got := executeLocalMCPTask(context.Background(), command{ID: "test-local-mcp", TimeoutSeconds: 5}, payload, cfg)
	if got.ExitCode != 0 {
		t.Fatalf("local MCP call failed: %s", got.Error)
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(got.Output), &response); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	if response["content"] == nil {
		t.Fatalf("missing MCP tool content: %#v", response)
	}
}

func localMCPTestServer() {
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	var initialize map[string]any
	if dec.Decode(&initialize) != nil {
		os.Exit(20)
	}
	_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "test", "version": "1"}}})
	var initialized map[string]any
	if dec.Decode(&initialized) != nil {
		os.Exit(21)
	}
	var call map[string]any
	if dec.Decode(&call) != nil {
		os.Exit(22)
	}
	_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 2, "result": map[string]any{"content": []any{map[string]any{"type": "text", "text": "hello"}}}})
	os.Exit(0)
}

func TestLocalMCPAllowlistRejectsOutsidePathsAndSymlinkEscapes(t *testing.T) {
	root := t.TempDir()
	allowed := filepath.Join(root, "allowed")
	work := filepath.Join(root, "work")
	if err := os.Mkdir(allowed, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	executable, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resolveLocalMCPExecutable(executable, []string{allowed}); err == nil {
		t.Fatal("executable outside approved root was accepted")
	}
	link := filepath.Join(allowed, "escape")
	if err := os.Symlink(executable, link); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveLocalMCPExecutable(link, []string{allowed}); err == nil {
		t.Fatal("executable symlink escaping approved root was accepted")
	}
	if _, err := resolveLocalMCPWorkingDirectory(root, []string{work}); err == nil {
		t.Fatal("working directory outside approved root was accepted")
	}
	if _, err := resolveLocalMCPExecutable(executable, nil); err == nil {
		t.Fatal("empty executable allowlist was accepted")
	}
	if _, err := resolveLocalMCPWorkingDirectory("", nil); err == nil {
		t.Fatal("empty working-directory allowlist was accepted")
	}
	if got, err := resolveLocalMCPWorkingDirectory("", []string{work}); err != nil || got != work {
		t.Fatalf("default working directory should resolve to approved root: got %q, err %v", got, err)
	}
}

func TestLocalMCPRootsRequirePrivatePermissionsOnRootAndAncestors(t *testing.T) {
	base := t.TempDir()
	allowed := filepath.Join(base, "allowed")
	if err := os.Mkdir(allowed, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := canonicalLocalMCPRoots([]string{allowed}); err != nil {
		t.Fatalf("private root below sticky temp parent should be accepted: %v", err)
	}

	if err := os.Chmod(allowed, 0770); err != nil {
		t.Fatal(err)
	}
	if _, err := canonicalLocalMCPRoots([]string{allowed}); err == nil {
		t.Fatal("group-writable allowlist root was accepted")
	}
	if err := os.Chmod(allowed, 0700); err != nil {
		t.Fatal(err)
	}

	parent := filepath.Join(base, "writable-parent")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(parent, "allowed")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := canonicalLocalMCPRoots([]string{child}); err == nil {
		t.Fatal("allowlist below a non-sticky world-writable parent was accepted")
	}
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
}

func TestLocalMCPRejectsWritableNestedPathsAndExecutables(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "approved")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	writableDir := filepath.Join(root, "nested")
	if err := os.Mkdir(writableDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(writableDir, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveLocalMCPWorkingDirectory(writableDir, []string{root}); err == nil {
		t.Fatal("working directory with an untrusted-writable nested component was accepted")
	}

	binary, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	writableExecutable := filepath.Join(root, "writable-helper")
	if err := os.WriteFile(writableExecutable, binary, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(writableExecutable, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveLocalMCPExecutable(writableExecutable, []string{root}); err == nil {
		t.Fatal("group/world-writable executable was accepted")
	}
}
