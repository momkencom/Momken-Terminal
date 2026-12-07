package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPAccountIsolationForSessionsAndSSHKeys(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var otherUserID, otherHostID, foreignSessionID string
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users(email,display_name) VALUES($1,'Other MCP owner') RETURNING id::text`, fmt.Sprintf("mcp-isolation-%d@integration.test", time.Now().UnixNano())).Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	defer f.db.ExecContext(context.Background(), `DELETE FROM users WHERE id=$1`, otherUserID)
	if err := f.db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'foreign-host','127.0.0.1',22,'tester','password') RETURNING id::text`, otherUserID).Scan(&otherHostID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `INSERT INTO terminal_sessions(user_id,host_id,state) VALUES($1,$2,'active') RETURNING id::text`, otherUserID, otherHostID).Scan(&foreignSessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO ssh_keys(user_id,name,key_type,public_key,fingerprint,private_key_ciphertext) VALUES($1,'foreign-secret-key','ssh-ed25519','ssh-ed25519 AAAATEST foreign','SHA256:foreign-test',decode('505249564154455f4b45595f53454e54494e454c','hex'))`, otherUserID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO terminal_sessions(user_id,host_id,state) VALUES($1,$2,'active')`, f.userID, f.hostID); err != nil {
		t.Fatal(err)
	}

	server := f.handler.newMCPServer(f.auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-isolation-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"terminal_session_read", map[string]any{"session_id": foreignSessionID}},
		{"terminal_session_write", map[string]any{"session_id": foreignSessionID, "data": "unauthorized"}},
		{"terminal_session_close", map[string]any{"session_id": foreignSessionID}},
		{"terminal_tunnels_list", map[string]any{"session_id": foreignSessionID}},
		{"terminal_tunnel_create", map[string]any{"session_id": foreignSessionID, "config": map[string]any{"type": "local", "local_host": "127.0.0.1", "local_port": 0, "remote_host": "127.0.0.1", "remote_port": 22}}},
	} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil {
			t.Fatalf("%s transport error: %v", call.name, err)
		}
		if result == nil || !result.IsError {
			t.Errorf("%s accessed another user's session: %#v", call.name, result)
		}
	}

	listed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_sessions_list"})
	if err != nil {
		t.Fatal(err)
	}
	if listed == nil || listed.IsError {
		t.Fatalf("terminal_sessions_list failed: %#v", listed)
	}
	listedJSON, _ := json.Marshal(listed.StructuredContent)
	listedText := string(listedJSON)
	if strings.Contains(listedText, foreignSessionID) || strings.Contains(listedText, otherHostID) {
		t.Fatalf("terminal session listing leaked foreign session or host: %s", listedText)
	}

	keys, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "ssh_keys_list"})
	if err != nil {
		t.Fatal(err)
	}
	if keys == nil || keys.IsError {
		t.Fatalf("ssh_keys_list failed: %#v", keys)
	}
	keyJSON, _ := json.Marshal(keys.StructuredContent)
	keyText := string(keyJSON)
	if strings.Contains(keyText, "foreign-secret-key") || strings.Contains(keyText, "SHA256:foreign-test") || strings.Contains(keyText, "PRIVATE_KEY_SENTINEL") {
		t.Fatalf("SSH key listing leaked another account's key material: %s", keyText)
	}
}

func TestMCPRestrictedTokenFiltersSessionsAndSSHPrivateKeyMaterial(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var restrictedHostID, restrictedSessionID string
	if err := f.db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'restricted-host','127.0.0.1',22,'tester','password') RETURNING id::text`, f.userID).Scan(&restrictedHostID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `INSERT INTO terminal_sessions(user_id,host_id,state) VALUES($1,$2,'active') RETURNING id::text`, f.userID, restrictedHostID).Scan(&restrictedSessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO ssh_keys(user_id,name,key_type,public_key,fingerprint,private_key_ciphertext) VALUES($1,'visible-public-key','ssh-ed25519','ssh-ed25519 AAAATEST public-only','SHA256:public-only-test',convert_to('PRIVATE_KEY_SENTINEL_DO_NOT_EXPOSE','UTF8'))`, f.userID); err != nil {
		t.Fatal(err)
	}

	auth := f.auth
	if _, err := f.db.ExecContext(ctx, `INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, auth.tokenID, f.hostID); err != nil {
		t.Fatal(err)
	}
	auth.hostRestrictionsEnabled = true
	auth.allowedHosts = []string{f.hostID}
	server := f.handler.newMCPServer(auth)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-restricted-isolation-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "terminal_sessions_list"})
	if err != nil {
		t.Fatal(err)
	}
	if listed == nil || listed.IsError {
		t.Fatalf("terminal_sessions_list failed: %#v", listed)
	}
	listedJSON, _ := json.Marshal(listed.StructuredContent)
	listedText := string(listedJSON)
	if strings.Contains(listedText, restrictedSessionID) || strings.Contains(listedText, restrictedHostID) {
		t.Fatalf("restricted token listed a disallowed host session: %s", listedText)
	}

	keys, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "ssh_keys_list"})
	if err != nil {
		t.Fatal(err)
	}
	if keys == nil || keys.IsError {
		t.Fatalf("ssh_keys_list failed: %#v", keys)
	}
	keyJSON, _ := json.Marshal(keys.StructuredContent)
	keyText := string(keyJSON)
	if !strings.Contains(keyText, "visible-public-key") || !strings.Contains(keyText, "SHA256:public-only-test") {
		t.Fatalf("expected public key metadata missing: %s", keyText)
	}
	if strings.Contains(keyText, "PRIVATE_KEY_SENTINEL_DO_NOT_EXPOSE") {
		t.Fatalf("SSH private key material was exposed: %s", keyText)
	}
}

func TestMCPTokenLifecycleExpiryAndImmediateRevocation(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	token := "mcp_" + f.email
	hash := sha256.Sum256([]byte(token))
	if _, err := f.db.Exec(`UPDATE mcp_tokens SET token_hash=$1 WHERE id=$2`, hash[:], f.auth.tokenID); err != nil {
		t.Fatal(err)
	}
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalls++
		auth, ok := r.Context().Value(mcpAuthContextKey{}).(mcpAuth)
		if !ok || auth.userID != f.userID || auth.tokenID == "" {
			t.Errorf("authenticated token context mismatch: %#v", auth)
		}
		if nextCalls == 1 && auth.tokenID != f.auth.tokenID {
			t.Errorf("first token ID = %q, want %q", auth.tokenID, f.auth.tokenID)
		}
		if nextCalls == 2 && auth.tokenID == f.auth.tokenID {
			t.Errorf("second token reused revoked/expired token identity")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handler := f.handler.authenticateMCP(next)

	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	first := request()
	if first.Code != http.StatusNoContent || nextCalls != 1 {
		t.Fatalf("valid token status=%d calls=%d", first.Code, nextCalls)
	}
	var lastUsed time.Time
	if err := f.db.QueryRow(`SELECT last_used_at FROM mcp_tokens WHERE id=$1`, f.auth.tokenID).Scan(&lastUsed); err != nil {
		t.Fatal(err)
	}
	if lastUsed.IsZero() {
		t.Fatal("successful authentication did not update last_used_at")
	}

	if _, err := f.db.Exec(`UPDATE mcp_tokens SET revoked_at=now() WHERE id=$1`, f.auth.tokenID); err != nil {
		t.Fatal(err)
	}
	revoked := request()
	if revoked.Code != http.StatusUnauthorized || nextCalls != 1 {
		t.Fatalf("revoked token status=%d calls=%d; want 401 and no additional handler call", revoked.Code, nextCalls)
	}

	if _, err := f.db.Exec(`UPDATE mcp_tokens SET revoked_at=NULL,expires_at=now()-interval '1 second' WHERE id=$1`, f.auth.tokenID); err != nil {
		t.Fatal(err)
	}
	expired := request()
	if expired.Code != http.StatusUnauthorized || nextCalls != 1 {
		t.Fatalf("expired token status=%d calls=%d; want 401 and no additional handler call", expired.Code, nextCalls)
	}

	// A different token remains valid: lifecycle state is bound to the token row,
	// not to the account or the shared middleware instance.
	otherRaw := "mcp_lifecycle_other_token"
	otherHash := sha256.Sum256([]byte(otherRaw))
	var otherTokenID string
	if err := f.db.QueryRow(`INSERT INTO mcp_tokens(user_id,name,token_hash,scopes,expires_at) VALUES($1,'other-valid-token',$2,ARRAY['read']::text[],now()+interval '1 hour') RETURNING id::text`, f.userID, otherHash[:]).Scan(&otherTokenID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+otherRaw)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || nextCalls != 2 {
		t.Fatalf("independent valid token status=%d calls=%d", rec.Code, nextCalls)
	}
}

func TestMCPHostAuthorizationUsesCurrentDatabaseGrant(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, `UPDATE mcp_tokens SET host_restrictions_enabled=TRUE WHERE id=$1`, f.auth.tokenID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, f.auth.tokenID, f.hostID); err != nil {
		t.Fatal(err)
	}
	staleAuth := f.auth
	staleAuth.hostRestrictionsEnabled = true
	staleAuth.allowedHosts = nil
	if !mcpTokenHostAllowed(ctx, f.db, staleAuth, f.hostID) {
		t.Fatal("current database grant must authorize the selected device even when the auth snapshot is stale")
	}
	if _, err := f.db.ExecContext(ctx, `DELETE FROM mcp_token_hosts WHERE token_id=$1 AND host_id=$2`, f.auth.tokenID, f.hostID); err != nil {
		t.Fatal(err)
	}
	if mcpTokenHostAllowed(ctx, f.db, staleAuth, f.hostID) {
		t.Fatal("revoking the device grant must deny access immediately")
	}
}
