package main

import (
	"encoding/json"
	"os"
	"os/exec"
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
	executable, err := filepath.Abs(os.Args[0])
	if err != nil { t.Fatal(err) }
	payload := localMCPTaskPayload{
		Command: executable,
		Args: []string{"-test.run=TestLocalMCPCallUsesStdioWithoutShell"},
		Environment: map[string]string{"MOMKEN_LOCAL_MCP_HELPER":"1"},
		Operation: "tools/call",
		ToolName: "echo",
		Arguments: map[string]any{"message":"hello"},
	}
	got := executeLocalMCPTask(command{ID:"test-local-mcp",TimeoutSeconds:5},payload)
	if got.ExitCode != 0 { t.Fatalf("local MCP call failed: %s",got.Error) }
	var response map[string]any
	if err := json.Unmarshal([]byte(got.Output),&response); err != nil { t.Fatalf("invalid response JSON: %v",err) }
	if response["result"] == nil { t.Fatalf("missing tool result: %#v",response) }
}

func localMCPTestServer() {
	_ = exec.Command // keep helper isolated from the production process launcher
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	var initialize map[string]any
	if dec.Decode(&initialize) != nil { os.Exit(20) }
	_ = enc.Encode(map[string]any{"jsonrpc":"2.0","id":1,"result":map[string]any{"protocolVersion":"2025-03-26","capabilities":map[string]any{"tools":map[string]any{}},"serverInfo":map[string]any{"name":"test","version":"1"}}})
	var initialized map[string]any
	if dec.Decode(&initialized) != nil { os.Exit(21) }
	var call map[string]any
	if dec.Decode(&call) != nil { os.Exit(22) }
	_ = enc.Encode(map[string]any{"jsonrpc":"2.0","id":2,"result":map[string]any{"content":[]any{map[string]any{"type":"text","text":"hello"}}}})
	os.Exit(0)
}
