package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const integrationAdminKey = "integration-test-admin-key-32-bytes-minimum"

type postgresApprovalFixture struct {
	db      *sql.DB
	handler *Handler
	auth    mcpAuth
	hostID  string
	userID  string
	email   string
}

func newPostgresApprovalFixture(t *testing.T) *postgresApprovalFixture {
	t.Helper()
	dsn := os.Getenv("MOMKEN_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MOMKEN_TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("connect to PostgreSQL test database: %v", err)
	}

	email := fmt.Sprintf("mcp-approval-%d@integration.test", time.Now().UnixNano())
	var userID, hostID, tokenID string
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,display_name) VALUES($1,'MCP integration test') RETURNING id::text`, email).Scan(&userID); err != nil {
		t.Fatalf("create fixture user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id=$1`, userID) })
	if err := db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'integration-host','127.0.0.1',22,'tester','password') RETURNING id::text`, userID).Scan(&hostID); err != nil {
		t.Fatalf("create fixture host: %v", err)
	}
	tokenHash := sha256.Sum256([]byte(email))
	if err := db.QueryRowContext(ctx, `INSERT INTO mcp_tokens(user_id,name,token_hash,scopes) VALUES($1,'integration-token',$2,ARRAY['read','write','exec']::text[]) RETURNING id::text`, userID, tokenHash[:]).Scan(&tokenID); err != nil {
		t.Fatalf("create fixture MCP token: %v", err)
	}
	return &postgresApprovalFixture{
		db:      db,
		handler: &Handler{db: db, userEmail: email, mcpAdminKey: integrationAdminKey},
		auth:    mcpAuth{userID: userID, tokenID: tokenID, scopes: []string{"read", "write", "exec"}},
		hostID:  hostID,
		userID:  userID,
		email:   email,
	}
}

func (f *postgresApprovalFixture) create(t *testing.T, suffix string) (string, []byte) {
	t.Helper()
	payload := map[string]any{"path": "/tmp/" + suffix, "content": "test-content"}
	hash := mcpApprovalPayloadHash("write_file", f.hostID, payload)
	id, err := f.handler.createMCPApproval(context.Background(), f.auth, f.hostID, "write_file", hash, map[string]any{"path": payload["path"], "content_bytes": 12})
	if err != nil {
		t.Fatalf("create MCP approval in PostgreSQL: %v", err)
	}
	return id, hash
}

func (f *postgresApprovalFixture) decide(t *testing.T, id, decision string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(mcpApprovalDecisionInput{Decision: decision, Note: "integration test"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp/approvals/"+id, bytes.NewReader(body))
	req.Header.Set("X-Momken-Admin-Key", integrationAdminKey)
	req.SetPathValue("id", id)
	response := httptest.NewRecorder()
	f.handler.decideMCPApproval(response, req)
	return response
}

func TestMCPApprovalPostgresLifecycleAndReplayProtection(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	id, hash := f.create(t, "lifecycle")
	var status string
	var expiresAt time.Time
	if err := f.db.QueryRow(`SELECT status,expires_at FROM mcp_approvals WHERE id=$1`, id).Scan(&status, &expiresAt); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || time.Until(expiresAt) <= 9*time.Minute || time.Until(expiresAt) > 10*time.Minute {
		t.Fatalf("new approval state/expiry = %q / %s, want pending and about ten minutes", status, time.Until(expiresAt))
	}
	if response := f.decide(t, id, "approved"); response.Code != http.StatusOK {
		t.Fatalf("approve request status = %d, body=%s", response.Code, response.Body.String())
	}
	if err := f.handler.consumeMCPApproval(context.Background(), f.auth, id, f.hostID, "write_file", hash); err != nil {
		t.Fatalf("consume approved operation: %v", err)
	}
	if err := f.db.QueryRow(`SELECT status FROM mcp_approvals WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "consumed" {
		t.Fatalf("approval status after consumption = %q, want consumed", status)
	}
	if err := f.handler.consumeMCPApproval(context.Background(), f.auth, id, f.hostID, "write_file", hash); err == nil {
		t.Fatal("replayed approval unexpectedly succeeded")
	}
	if response := f.decide(t, id, "approved"); response.Code != http.StatusConflict {
		t.Fatalf("second decision status = %d, want conflict", response.Code)
	}
}

func TestMCPApprovalPostgresBindsEveryOperationIdentityField(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	id, hash := f.create(t, "identity")
	if response := f.decide(t, id, "approved"); response.Code != http.StatusOK {
		t.Fatalf("approve request status = %d, body=%s", response.Code, response.Body.String())
	}
	cases := []struct {
		name string
		auth mcpAuth
		host string
		tool string
		hash []byte
	}{
		{name: "wrong user", auth: mcpAuth{userID: "00000000-0000-0000-0000-000000000001", tokenID: f.auth.tokenID}, host: f.hostID, tool: "write_file", hash: hash},
		{name: "wrong token", auth: mcpAuth{userID: f.userID, tokenID: "00000000-0000-0000-0000-000000000002"}, host: f.hostID, tool: "write_file", hash: hash},
		{name: "wrong host", auth: f.auth, host: "00000000-0000-0000-0000-000000000003", tool: "write_file", hash: hash},
		{name: "wrong tool", auth: f.auth, host: f.hostID, tool: "run_command", hash: hash},
		{name: "changed payload", auth: f.auth, host: f.hostID, tool: "write_file", hash: mcpApprovalPayloadHash("write_file", f.hostID, map[string]any{"path": "/tmp/changed"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := f.handler.consumeMCPApproval(context.Background(), tc.auth, id, tc.host, tc.tool, tc.hash); err == nil {
				t.Fatal("mismatched operation unexpectedly consumed approval")
			}
		})
	}
	var status string
	if err := f.db.QueryRow(`SELECT status FROM mcp_approvals WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "approved" {
		t.Fatalf("mismatched attempts changed approval status to %q", status)
	}
}

func TestMCPApprovalPostgresExpiryAndConcurrentSingleUse(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	expiredID, expiredHash := f.create(t, "expired")
	if _, err := f.db.Exec(`UPDATE mcp_approvals SET status='approved',expires_at=now()-interval '1 second' WHERE id=$1`, expiredID); err != nil {
		t.Fatal(err)
	}
	if err := f.handler.consumeMCPApproval(context.Background(), f.auth, expiredID, f.hostID, "write_file", expiredHash); err == nil {
		t.Fatal("expired approval unexpectedly succeeded")
	}
	var expiredStatus string
	if err := f.db.QueryRow(`SELECT status FROM mcp_approvals WHERE id=$1`, expiredID).Scan(&expiredStatus); err != nil {
		t.Fatal(err)
	}
	if expiredStatus != "expired" {
		t.Fatalf("expired approval status = %q, want expired", expiredStatus)
	}

	id, hash := f.create(t, "concurrent")
	if response := f.decide(t, id, "approved"); response.Code != http.StatusOK {
		t.Fatalf("approve request status = %d, body=%s", response.Code, response.Body.String())
	}
	const attempts = 24
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := f.handler.consumeMCPApproval(context.Background(), f.auth, id, f.hostID, "write_file", hash); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	if successes != 1 {
		t.Fatalf("concurrent PostgreSQL consumers succeeded %d times, want exactly one", successes)
	}
	var status string
	if err := f.db.QueryRow(`SELECT status FROM mcp_approvals WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "consumed" {
		t.Fatalf("concurrently consumed approval status = %q, want consumed", status)
	}
}

func startApprovalTestSSHServer(t *testing.T) (string, []byte, *atomic.Int32, <-chan string) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PasswordCallback: func(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if conn.User() != "tester" || string(password) != "test-password" {
			return nil, fmt.Errorf("invalid test credentials")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	var executed atomic.Int32
	commands := make(chan string, 4)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				server, channels, requests, err := ssh.NewServerConn(conn, config)
				if err != nil {
					_ = conn.Close()
					return
				}
				defer server.Close()
				go ssh.DiscardRequests(requests)
				for incoming := range channels {
					if incoming.ChannelType() != "session" {
						_ = incoming.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					channel, reqs, err := incoming.Accept()
					if err != nil {
						continue
					}
					go func(ch ssh.Channel, reqs <-chan *ssh.Request) {
						defer ch.Close()
						for req := range reqs {
							if req.Type == "subsystem" {
								var payload struct{ Name string }
								if ssh.Unmarshal(req.Payload, &payload) != nil || payload.Name != "sftp" {
									_ = req.Reply(false, nil)
									continue
								}
								_ = req.Reply(true, nil)
								server, err := sftp.NewServer(ch)
								if err == nil {
									_ = server.Serve()
									_ = server.Close()
								}
								return
							}
							if req.Type != "exec" {
								_ = req.Reply(false, nil)
								continue
							}
							var payload struct{ Command string }
							if ssh.Unmarshal(req.Payload, &payload) != nil {
								_ = req.Reply(false, nil)
								continue
							}
							_ = req.Reply(true, nil)
							executed.Add(1)
							commands <- payload.Command
							_, _ = ch.Write([]byte("executed-on-test-ssh"))
							_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
							return
						}
					}(channel, reqs)
				}
			}(conn)
		}
	}()
	return listener.Addr().String(), signer.PublicKey().Marshal(), &executed, commands
}

func approvalIDFromMCPResult(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	contentJSON, _ := json.Marshal(result.Content)
	parts := bytes.SplitN(contentJSON, []byte("approval_id="), 2)
	if len(parts) != 2 {
		t.Fatalf("approval ID not present in MCP response: %s", contentJSON)
	}
	candidate := strings.SplitN(string(parts[1]), ";", 2)[0]
	candidate = strings.Trim(candidate, `" ]}`)
	if len(candidate) < 36 {
		t.Fatalf("invalid approval ID in MCP response: %s", contentJSON)
	}
	return candidate[:36]
}

func TestMCPApprovalPostgresGatesRealSSHExecutionAndAuditsSafely(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	address, hostKey, executed, commands := startApprovalTestSSHServer(t)
	var encrypted string
	var err error
	key := bytes.Repeat([]byte{0x42}, 32)
	encrypted, err = secretbox.Encrypt(key, "test-password")
	if err != nil {
		t.Fatal(err)
	}
	var hostID string
	parts := strings.Split(address, ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,credential_ciphertext,trusted_host_key) VALUES($1,'test-ssh','127.0.0.1',$2,'tester','password',$3,$4) RETURNING id::text`, f.userID, port, encrypted, hostKey).Scan(&hostID); err != nil {
		t.Fatalf("create pinned SSH test host: %v", err)
	}
	f.handler.encryptionKey = key
	f.handler.sessions = terminal.NewManager("")
	if _, err := f.db.Exec(`INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, f.auth.tokenID, hostID); err != nil {
		t.Fatal(err)
	}
	f.auth.hostRestrictionsEnabled = true
	f.auth.allowedHosts = []string{hostID}
	f.auth.requireApproval = true

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "approval-integration", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect MCP test client: %v", err)
	}
	defer session.Close()

	command := "printf sensitive-command-marker"
	first, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run_command", Arguments: map[string]any{"host_id": hostID, "command": command, "timeout_seconds": 5}})
	if err != nil {
		t.Fatalf("request approval: %v", err)
	}
	if first == nil || !first.IsError {
		t.Fatalf("unapproved command result = %#v, want approval-required error", first)
	}
	if executed.Load() != 0 {
		t.Fatal("SSH command executed before human approval")
	}
	pendingID := approvalIDFromMCPResult(t, first)
	changedPayload, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run_command", Arguments: map[string]any{"host_id": hostID, "command": "printf altered-command", "timeout_seconds": 5, "approval_id": pendingID}})
	if err != nil {
		t.Fatalf("attempt altered payload: %v", err)
	}
	if changedPayload == nil || !changedPayload.IsError {
		t.Fatal("approval accepted a changed command payload")
	}
	if executed.Load() != 0 {
		t.Fatal("changed payload reached SSH server")
	}
	if response := f.decide(t, pendingID, "approved"); response.Code != http.StatusOK {
		t.Fatalf("approve request: %d %s", response.Code, response.Body.String())
	}

	approved, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run_command", Arguments: map[string]any{"host_id": hostID, "command": command, "timeout_seconds": 5, "approval_id": pendingID}})
	if err != nil {
		t.Fatalf("execute approved command: %v", err)
	}
	if approved == nil || approved.IsError {
		t.Fatalf("approved command failed: %#v", approved)
	}
	select {
	case got := <-commands:
		if got != command {
			t.Fatalf("SSH server received %q, want exact command", got)
		}
	case <-ctx.Done():
		t.Fatal("SSH server did not receive the approved command")
	}
	if executed.Load() != 1 {
		t.Fatalf("SSH execution count = %d, want one", executed.Load())
	}

	replayed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run_command", Arguments: map[string]any{"host_id": hostID, "command": command, "timeout_seconds": 5, "approval_id": pendingID}})
	if err != nil {
		t.Fatalf("replay MCP call: %v", err)
	}
	if replayed == nil || !replayed.IsError {
		t.Fatal("replayed approval unexpectedly succeeded")
	}
	if executed.Load() != 1 {
		t.Fatalf("replay reached SSH server; execution count = %d", executed.Load())
	}

	rejectedCommand := "printf rejected-command-marker"
	rejectedRequest, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run_command", Arguments: map[string]any{"host_id": hostID, "command": rejectedCommand, "timeout_seconds": 5}})
	if err != nil {
		t.Fatalf("request rejected operation approval: %v", err)
	}
	rejectedID := approvalIDFromMCPResult(t, rejectedRequest)
	if response := f.decide(t, rejectedID, "rejected"); response.Code != http.StatusOK {
		t.Fatalf("reject request: %d %s", response.Code, response.Body.String())
	}
	rejectedExecution, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run_command", Arguments: map[string]any{"host_id": hostID, "command": rejectedCommand, "timeout_seconds": 5, "approval_id": rejectedID}})
	if err != nil {
		t.Fatalf("attempt rejected operation: %v", err)
	}
	if rejectedExecution == nil || !rejectedExecution.IsError {
		t.Fatal("rejected approval unexpectedly executed")
	}
	if executed.Load() != 1 {
		t.Fatalf("rejected operation reached SSH server; execution count = %d", executed.Load())
	}

	var auditCount int
	var metadata string
	if err := f.db.QueryRow(`SELECT count(*), COALESCE(max(metadata::text),'') FROM audit_events WHERE user_id=$1 AND action='mcp.tool.called' AND metadata->>'tool'='run_command'`, f.userID).Scan(&auditCount, &metadata); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("MCP run_command audit rows = %d, want one", auditCount)
	}
	if strings.Contains(metadata, command) || strings.Contains(metadata, "sensitive-command-marker") {
		t.Fatalf("audit metadata leaked raw command: %s", metadata)
	}
	if !strings.Contains(metadata, "command_sha256") || !strings.Contains(metadata, "exit_code") {
		t.Fatalf("audit metadata missing safe execution evidence: %s", metadata)
	}
	if !strings.Contains(metadata, f.auth.tokenID) || !strings.Contains(metadata, pendingID) || !strings.Contains(metadata, `"approval_decision": "approved"`) {
		t.Fatalf("audit metadata must include token identity and approved approval reference: %s", metadata)
	}
}

func TestMCPApprovalPostgresGatesRealSFTPWriteAndCreatesVerifiedBackup(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	address, hostKey, _, _ := startApprovalTestSSHServer(t)
	key := bytes.Repeat([]byte{0x42}, 32)
	encrypted, err := secretbox.Encrypt(key, "test-password")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(address, ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatal(err)
	}
	var hostID string
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,credential_ciphertext,trusted_host_key) VALUES($1,'test-sftp','127.0.0.1',$2,'tester','password',$3,$4) RETURNING id::text`, f.userID, port, encrypted, hostKey).Scan(&hostID); err != nil {
		t.Fatalf("create pinned SFTP test host: %v", err)
	}
	f.handler.encryptionKey = key
	f.handler.sessions = terminal.NewManager("")
	if _, err := f.db.Exec(`INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, f.auth.tokenID, hostID); err != nil {
		t.Fatal(err)
	}
	f.auth.hostRestrictionsEnabled = true
	f.auth.allowedHosts = []string{hostID}
	f.auth.requireApproval = true

	tempDir := t.TempDir()
	remotePath := filepath.Join(tempDir, "document.txt")
	original := []byte("original-version")
	if err := os.WriteFile(remotePath, original, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "sftp-approval-integration", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect MCP test client: %v", err)
	}
	defer session.Close()

	read, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_file", Arguments: map[string]any{"host_id": hostID, "path": remotePath}})
	if err != nil || read == nil || read.IsError {
		t.Fatalf("read original over SFTP: result=%#v err=%v", read, err)
	}
	var readPayload struct {
		SHA256 string `json:"sha256"`
	}
	readJSON, _ := json.Marshal(read.Content)
	var readParts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(readJSON, &readParts); err != nil || len(readParts) == 0 {
		t.Fatalf("decode read_file MCP content: %s (%v)", readJSON, err)
	}
	if err := json.Unmarshal([]byte(readParts[0].Text), &readPayload); err != nil || len(readPayload.SHA256) != 64 {
		t.Fatalf("read_file did not return SHA-256: %s (%v)", readJSON, err)
	}
	updated := "updated-sensitive-file-marker"
	args := map[string]any{"host_id": hostID, "path": remotePath, "content": updated, "expected_sha256": readPayload.SHA256}
	pending, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "write_file", Arguments: args})
	if err != nil || pending == nil || !pending.IsError {
		t.Fatalf("write without approval should be blocked: result=%#v err=%v", pending, err)
	}
	unchanged, err := os.ReadFile(remotePath)
	if err != nil || !bytes.Equal(unchanged, original) {
		t.Fatalf("file changed before approval: %q err=%v", unchanged, err)
	}
	approvalID := approvalIDFromMCPResult(t, pending)
	alteredArgs := map[string]any{"host_id": hostID, "path": remotePath, "content": "altered-payload", "expected_sha256": readPayload.SHA256, "approval_id": approvalID}
	altered, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "write_file", Arguments: alteredArgs})
	if err != nil || altered == nil || !altered.IsError {
		t.Fatalf("changed payload must not consume approval: result=%#v err=%v", altered, err)
	}
	if response := f.decide(t, approvalID, "approved"); response.Code != http.StatusOK {
		t.Fatalf("approve SFTP write: %d %s", response.Code, response.Body.String())
	}
	args["approval_id"] = approvalID
	written, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "write_file", Arguments: args})
	if err != nil || written == nil || written.IsError {
		t.Fatalf("approved SFTP write failed: result=%#v err=%v", written, err)
	}
	actual, err := os.ReadFile(remotePath)
	if err != nil || string(actual) != updated {
		t.Fatalf("written content = %q, err=%v", actual, err)
	}
	var writePayload struct {
		SHA256     string `json:"sha256"`
		BackupPath string `json:"backup_path"`
	}
	writeJSON, _ := json.Marshal(written.Content)
	var writeParts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(writeJSON, &writeParts); err != nil || len(writeParts) == 0 {
		t.Fatalf("decode write_file MCP content: %s (%v)", writeJSON, err)
	}
	if err := json.Unmarshal([]byte(writeParts[0].Text), &writePayload); err != nil || len(writePayload.SHA256) != 64 || writePayload.BackupPath == "" {
		t.Fatalf("write_file response missing hash/backup: %s (%v)", writeJSON, err)
	}
	backup, err := os.ReadFile(writePayload.BackupPath)
	if err != nil || !bytes.Equal(backup, original) {
		t.Fatalf("backup did not preserve original bytes: %q err=%v", backup, err)
	}
	originalHash := sha256.Sum256(original)
	if hex.EncodeToString(originalHash[:]) != readPayload.SHA256 {
		t.Fatal("read_file hash did not match original file")
	}
	newHash := sha256.Sum256([]byte(updated))
	if writePayload.SHA256 != hex.EncodeToString(newHash[:]) {
		t.Fatal("write_file hash did not match saved content")
	}
	replay, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "write_file", Arguments: args})
	if err != nil || replay == nil || !replay.IsError {
		t.Fatalf("replayed write approval unexpectedly succeeded: result=%#v err=%v", replay, err)
	}
	stillUpdated, err := os.ReadFile(remotePath)
	if err != nil || string(stillUpdated) != updated {
		t.Fatalf("replay changed file: %q err=%v", stillUpdated, err)
	}

	var metadata string
	if err := f.db.QueryRow(`SELECT metadata::text FROM audit_events WHERE user_id=$1 AND action='mcp.tool.called' AND metadata->>'tool'='write_file'`, f.userID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{f.auth.tokenID, approvalID, `"approval_decision": "approved"`, "backup_path", "sha256"} {
		if !strings.Contains(metadata, required) {
			t.Fatalf("write audit missing %q: %s", required, metadata)
		}
	}
	if strings.Contains(metadata, updated) {
		t.Fatalf("audit leaked file content: %s", metadata)
	}
}

func TestMCPPathPolicyResolvesSymlinksBeforeAllowlistChecks(t *testing.T) {
	address, hostKey, _, _ := startApprovalTestSSHServer(t)
	parts := strings.Split(address, ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	allowed := filepath.Join(root, "allowed")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(allowed, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("outside-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(allowed, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(allowed, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(allowed, "nested", "ok.txt"), []byte("inside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(allowed, "nested"), filepath.Join(root, "inside-link")); err != nil {
		t.Fatal(err)
	}
	manager := terminal.NewManager("")
	host := terminal.HostConfig{Hostname: "127.0.0.1", Port: port, Username: "tester", AuthType: "password", Credential: "test-password", TrustedHostKey: hostKey}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, tc := range []struct {
		name, requested string
		wantAllowed     bool
	}{
		{name: "normal file", requested: filepath.Join(allowed, "nested", "ok.txt"), wantAllowed: true},
		{name: "symlink stays inside root", requested: filepath.Join(root, "inside-link", "ok.txt"), wantAllowed: true},
		{name: "symlink escapes root", requested: filepath.Join(allowed, "escape", "secret.txt"), wantAllowed: false},
		{name: "sibling prefix", requested: allowed + "-other/secret.txt", wantAllowed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := manager.ValidatePathWithinRoots(ctx, host, tc.requested, []string{allowed})
			if tc.wantAllowed && err != nil {
				t.Fatalf("expected path to be allowed: %v", err)
			}
			if !tc.wantAllowed && err == nil {
				t.Fatal("path escaped the configured resolved root")
			}
		})
	}

	// The enforced APIs validate and perform the operation on the same SFTP session.
	entries, listedPath, err := manager.ListFilesWithinRoots(ctx, host, allowed, []string{allowed})
	if err != nil || listedPath != allowed || len(entries) == 0 {
		t.Fatalf("list within allowed root failed: path=%q entries=%#v err=%v", listedPath, entries, err)
	}
	contentPath := filepath.Join(allowed, "nested", "ok.txt")
	data, hash, err := manager.ReadTextFileWithinRoots(ctx, host, contentPath, []string{allowed})
	if err != nil || string(data) != "inside" || hash == "" {
		t.Fatalf("read within allowed root failed: data=%q hash=%q err=%v", data, hash, err)
	}
	if _, _, err := manager.ReadTextFileWithinRoots(ctx, host, filepath.Join(allowed, "escape", "secret.txt"), []string{allowed}); err == nil {
		t.Fatal("read operation followed a symlink outside the allowed root")
	}
	updatedHash, backup, err := manager.SaveTextFileWithinRoots(ctx, host, contentPath, hash, []byte("updated-inside"), []string{allowed})
	if err != nil || updatedHash == "" || backup == "" {
		t.Fatalf("write within allowed root failed: hash=%q backup=%q err=%v", updatedHash, backup, err)
	}
	updated, err := os.ReadFile(contentPath)
	if err != nil || string(updated) != "updated-inside" {
		t.Fatalf("allowed write did not update file: data=%q err=%v", updated, err)
	}
}
