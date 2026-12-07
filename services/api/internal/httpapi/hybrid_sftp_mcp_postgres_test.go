package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHybridMCPFileReadWriteToolsUseSSHWhenAgentUnavailable(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	address, hostKey, _, _ := startApprovalTestSSHServer(t)
	parts := strings.Split(address, ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{0x42}, 32)
	credential, err := secretbox.Encrypt(key, "test-password")
	if err != nil {
		t.Fatal(err)
	}
	var hostID string
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,credential_ciphertext,trusted_host_key,agent_token_hash,agent_last_seen_at) VALUES($1,'hybrid-sftp-test','127.0.0.1',$2,'tester','password','hybrid',$3,$4,'offline-agent-token',now()) RETURNING id::text`, f.userID, port, credential, hostKey).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	f.handler.encryptionKey = key
	f.handler.sessions = terminal.NewManager("")
	f.handler.mcpPublicOrigin = "https://mcp.test.invalid"
	if _, err := f.db.Exec(`INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, f.auth.tokenID, hostID); err != nil {
		t.Fatal(err)
	}
	f.auth.hostRestrictionsEnabled = true
	f.auth.allowedHosts = []string{hostID}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "hybrid-sftp-integration", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	call := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		result, callErr := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if callErr != nil {
			t.Fatalf("%s transport error: %v", name, callErr)
		}
		if result == nil || result.IsError {
			encoded, _ := json.Marshal(result)
			t.Fatalf("%s failed: %s", name, encoded)
		}
		return result
	}
	// Mark the Agent stale only after sftp_list queues its Agent task, proving
	// the in-flight fallback path rather than only offline-at-start selection.
	staleMarked := make(chan struct{})
	go func() {
		defer close(staleMarked)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var queuedID string
			if err := f.db.QueryRowContext(ctx, `SELECT id::text FROM agent_commands WHERE host_id=$1 AND state='queued' ORDER BY created_at DESC LIMIT 1`, hostID).Scan(&queuedID); err == nil {
				_, _ = f.db.ExecContext(ctx, `UPDATE hosts SET agent_last_seen_at=now()-interval '30 seconds' WHERE id=$1`, hostID)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	call("sftp_list", map[string]any{"host_id": hostID, "path": "."})
	<-staleMarked
	var expiredTasks int
	if err := f.db.QueryRow(`SELECT count(*) FROM agent_commands WHERE host_id=$1 AND state='expired'`, hostID).Scan(&expiredTasks); err != nil {
		t.Fatal(err)
	}
	if expiredTasks == 0 {
		t.Fatal("expected the unavailable Agent task to expire before SSH fallback")
	}
	call("list_files", map[string]any{"host_id": hostID, "path": "."})

	// Create a unique file in the test process working directory, which is the
	// SFTP server's test root; all subsequent remote writes stay inside it.
	dir, err := os.MkdirTemp(".", "hybrid-mcp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	name := filepath.Join(dir, fmt.Sprintf("file-%d.txt", time.Now().UnixNano()))
	original := "hybrid transport read baseline"
	if err := os.WriteFile(name, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	readArgs := map[string]any{"host_id": hostID, "path": name}
	call("read_file", readArgs)
	call("sftp_read", readArgs)
	call("download_link_create", map[string]any{"host_id": hostID, "path": name, "expires_minutes": 5})

	updated := "hybrid transport write_file"
	sum := sha256.Sum256([]byte(original))
	writeArgs := map[string]any{"host_id": hostID, "path": name, "content": updated, "expected_sha256": hex.EncodeToString(sum[:])}
	call("write_file", writeArgs)
	sum = sha256.Sum256([]byte(updated))
	writeArgs["content"] = "hybrid transport sftp_write"
	writeArgs["expected_sha256"] = hex.EncodeToString(sum[:])
	call("sftp_write", writeArgs)

	uploadName := name + ".upload"
	call("upload_file", map[string]any{"host_id": hostID, "path": uploadName, "content_base64": base64.StdEncoding.EncodeToString([]byte("upload smoke"))})
	call("sftp_rename", map[string]any{"host_id": hostID, "from": uploadName, "to": uploadName + ".renamed"})
	call("sftp_mkdir", map[string]any{"host_id": hostID, "path": name + ".dir"})
	call("sftp_delete", map[string]any{"host_id": hostID, "path": uploadName + ".renamed"})
	call("sftp_delete", map[string]any{"host_id": hostID, "path": name + ".dir"})
}
