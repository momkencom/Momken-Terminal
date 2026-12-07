package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHybridMCPInteractiveTerminalPrefersAgentPTY(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	key := bytes.Repeat([]byte{0x42}, 32)
	credential, err := secretbox.Encrypt(key, "test-password")
	if err != nil {
		t.Fatal(err)
	}
	f.handler.encryptionKey = key
	f.handler.sessions = terminal.NewManager("")
	var hostID string
	if err := f.db.QueryRowContext(context.Background(), "INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,credential_ciphertext,agent_token_hash,agent_last_seen_at) VALUES($1,'hybrid-pty','127.0.0.1',22,'agent','password','hybrid',$2,'agent-test-token',now()) RETURNING id::text", f.userID, credential).Scan(&hostID); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "hybrid-pty-integration", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var taskID string
			if err := f.db.QueryRowContext(ctx, "SELECT id::text FROM agent_commands WHERE host_id=$1 AND task_kind='terminal_open' AND state='queued' ORDER BY created_at DESC LIMIT 1", hostID).Scan(&taskID); err == nil {
				_, _ = f.db.ExecContext(ctx, "UPDATE agent_commands SET state='completed',output='terminal session started',exit_code=0,completed_at=now() WHERE id=$1", taskID)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()

	opened, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_session_open", Arguments: map[string]any{"host_id": hostID, "cols": 80, "rows": 24}})
	if err != nil || opened == nil || opened.IsError {
		t.Fatalf("terminal_session_open result=%#v content=%#v err=%v", opened, opened.Content, err)
	}
	encoded, _ := json.Marshal(opened.StructuredContent)
	var openData map[string]any
	if err := json.Unmarshal(encoded, &openData); err != nil {
		t.Fatal(err)
	}
	sessionID, _ := openData["session_id"].(string)
	status, _ := openData["status"].(string)
	if sessionID == "" || status != "active" {
		t.Fatalf("unexpected open response: %s", encoded)
	}
	<-workerDone

	var transportType string
	if err := f.db.QueryRowContext(ctx, "SELECT transport_type FROM terminal_sessions WHERE id=$1", sessionID).Scan(&transportType); err != nil {
		t.Fatal(err)
	}
	if transportType != "agent" {
		t.Fatalf("hybrid terminal transport=%q want agent", transportType)
	}
	tunnels, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_tunnels_list", Arguments: map[string]any{"session_id": sessionID}})
	if err != nil || tunnels == nil || tunnels.IsError {
		t.Fatalf("terminal_tunnels_list result=%#v err=%v", tunnels, err)
	}

	written, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_session_write", Arguments: map[string]any{"session_id": sessionID, "data": "echo agent-pty-ok\n"}})
	if err != nil || written == nil || written.IsError {
		t.Fatalf("terminal_session_write result=%#v err=%v", written, err)
	}
	var input string
	if err := f.db.QueryRowContext(ctx, "SELECT data FROM agent_terminal_io WHERE session_id=$1 AND direction='input' ORDER BY id DESC LIMIT 1", sessionID).Scan(&input); err != nil {
		t.Fatal(err)
	}
	decodedInput, err := base64.StdEncoding.DecodeString(input)
	if err != nil || string(decodedInput) != "echo agent-pty-ok\n" {
		t.Fatalf("Agent terminal input=%q err=%v", decodedInput, err)
	}

	output := base64.StdEncoding.EncodeToString([]byte("agent-pty-ok\r\n"))
	if _, err := f.db.ExecContext(ctx, "INSERT INTO agent_terminal_io(session_id,direction,data) VALUES($1,'output',$2)", sessionID, output); err != nil {
		t.Fatal(err)
	}
	read, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_session_read", Arguments: map[string]any{"session_id": sessionID, "cursor": 0, "wait_ms": 0}})
	if err != nil || read == nil || read.IsError {
		t.Fatalf("terminal_session_read result=%#v err=%v", read, err)
	}
	readJSON, _ := json.Marshal(read.StructuredContent)
	if !strings.Contains(string(readJSON), "agent-pty-ok") {
		t.Fatalf("Agent PTY output missing: %s", readJSON)
	}

	resized, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_session_resize", Arguments: map[string]any{"session_id": sessionID, "cols": 100, "rows": 30}})
	if err != nil || resized == nil || resized.IsError {
		t.Fatalf("terminal_session_resize result=%#v err=%v", resized, err)
	}
	var cols, rows int
	if err := f.db.QueryRowContext(ctx, "SELECT cols,rows FROM terminal_sessions WHERE id=$1", sessionID).Scan(&cols, &rows); err != nil {
		t.Fatal(err)
	}
	if cols != 100 || rows != 30 {
		t.Fatalf("Agent PTY dimensions=%dx%d want 100x30", cols, rows)
	}

	closed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_session_close", Arguments: map[string]any{"session_id": sessionID}})
	if err != nil || closed == nil || closed.IsError {
		t.Fatalf("terminal_session_close result=%#v err=%v", closed, err)
	}
	var state string
	if err := f.db.QueryRowContext(ctx, "SELECT state FROM terminal_sessions WHERE id=$1", sessionID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "closed" {
		t.Fatalf("terminal session state=%q want closed", state)
	}

	legacyOpenWorker := make(chan struct{})
	go func() {
		defer close(legacyOpenWorker)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var taskID string
			if err := f.db.QueryRowContext(ctx, "SELECT id::text FROM agent_commands WHERE host_id=$1 AND task_kind='terminal_open' AND state='queued' ORDER BY created_at DESC LIMIT 1", hostID).Scan(&taskID); err == nil {
				_, _ = f.db.ExecContext(ctx, "UPDATE agent_commands SET state='completed',output='terminal session started',exit_code=0,completed_at=now() WHERE id=$1", taskID)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	legacyOpened, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "session_open", Arguments: map[string]any{"host_id": hostID}})
	if err != nil || legacyOpened == nil || legacyOpened.IsError {
		t.Fatalf("session_open result=%#v err=%v", legacyOpened, err)
	}
	legacyJSON, _ := json.Marshal(legacyOpened.StructuredContent)
	var legacyData map[string]any
	if err := json.Unmarshal(legacyJSON, &legacyData); err != nil {
		t.Fatal(err)
	}
	legacyID, _ := legacyData["session_id"].(string)
	if legacyID == "" {
		t.Fatalf("session_open did not return an id: %s", legacyJSON)
	}
	<-legacyOpenWorker

	legacyInputWorker := make(chan struct{})
	go func() {
		defer close(legacyInputWorker)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var inputData string
			if err := f.db.QueryRowContext(ctx, "SELECT data FROM agent_terminal_io WHERE session_id=$1 AND direction='input' ORDER BY id DESC LIMIT 1", legacyID).Scan(&inputData); err == nil {
				_, _ = f.db.ExecContext(ctx, "INSERT INTO agent_terminal_io(session_id,direction,data) VALUES($1,'output',$2)", legacyID, base64.StdEncoding.EncodeToString([]byte("mcp-session-ok\r\n")))
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	execResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "session_exec", Arguments: map[string]any{"session_id": legacyID, "command": "echo mcp-session-ok"}})
	if err != nil || execResult == nil || execResult.IsError {
		t.Fatalf("session_exec result=%#v err=%v", execResult, err)
	}
	execJSON, _ := json.Marshal(execResult.StructuredContent)
	var execData map[string]any
	if err := json.Unmarshal(execJSON, &execData); err != nil {
		t.Fatal(err)
	}
	if got, _ := execData["host_id"].(string); got != hostID {
		t.Fatalf("session_exec host_id=%q want %q; response=%s", got, hostID, execJSON)
	}
	if !strings.Contains(string(execJSON), "mcp-session-ok") {
		t.Fatalf("Agent session output missing: %s", execJSON)
	}
	<-legacyInputWorker
	listed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "session_list", Arguments: map[string]any{}})
	if err != nil || listed == nil || listed.IsError {
		t.Fatalf("session_list result=%#v err=%v", listed, err)
	}
	closedLegacy, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "session_close", Arguments: map[string]any{"session_id": legacyID}})
	if err != nil || closedLegacy == nil || closedLegacy.IsError {
		t.Fatalf("session_close result=%#v err=%v", closedLegacy, err)
	}
}
