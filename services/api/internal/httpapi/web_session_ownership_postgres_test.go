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
)

func TestRESTHostListUsesAuthenticatedSessionOwner(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	otherEmail := fmt.Sprintf("rest-session-owner-%d@integration.test", time.Now().UnixNano())
	var otherUserID, otherHostID string
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users(email,display_name) VALUES($1,'Second individual') RETURNING id::text`, otherEmail).Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.db.ExecContext(context.Background(), `DELETE FROM users WHERE id=$1`, otherUserID) })
	if err := f.db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'second-users-device','192.0.2.77',22,'second','password') RETURNING id::text`, otherUserID).Scan(&otherHostID); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	if err := f.handler.setSession(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/hosts", nil), otherUserID); err != nil {
		t.Fatal(err)
	}
	var sessionCookie string
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "momken_session" {
			sessionCookie = cookie.Value
		}
	}
	if sessionCookie == "" {
		t.Fatal("session cookie was not created")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/hosts", nil)
	req.AddCookie(&http.Cookie{Name: "momken_session", Value: sessionCookie})
	adminResponse := httptest.NewRecorder()
	if !f.handler.requireMCPAdmin(adminResponse, req) {
		t.Fatalf("authenticated individual account could not manage its own MCP approvals/tokens: status=%d body=%s", adminResponse.Code, adminResponse.Body.String())
	}
	response := httptest.NewRecorder()
	f.handler.webSessionGuard(http.HandlerFunc(f.handler.listHosts)).ServeHTTP(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("host list status = %d, body=%s", response.Code, response.Body.String())
	}

	var hosts []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &hosts); err != nil {
		t.Fatalf("decode host list: %v; body=%s", err, response.Body.String())
	}
	foundOwn, foundForeign := false, false
	for _, host := range hosts {
		foundOwn = foundOwn || host.ID == otherHostID
		foundForeign = foundForeign || host.ID == f.hostID
	}
	if !foundOwn || foundForeign || len(hosts) != 1 {
		t.Fatalf("session owner inventory mismatch: want only host %s, got %s", otherHostID, strings.TrimSpace(response.Body.String()))
	}
}

func TestRESTResourceListsAreScopedToAuthenticatedIndividual(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	otherEmail := fmt.Sprintf("rest-resource-owner-%d@integration.test", time.Now().UnixNano())
	var otherUserID, otherHostID, otherTokenID string
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users(email,display_name) VALUES($1,'Second resource owner') RETURNING id::text`, otherEmail).Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.db.ExecContext(context.Background(), `DELETE FROM users WHERE id=$1`, otherUserID) })
	if err := f.db.QueryRowContext(ctx, `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'second-owner-host','192.0.2.88',22,'second','password') RETURNING id::text`, otherUserID).Scan(&otherHostID); err != nil {
		t.Fatal(err)
	}
	tokenHash := sha256.Sum256([]byte(otherEmail))
	if err := f.db.QueryRowContext(ctx, `INSERT INTO mcp_tokens(user_id,name,token_hash,scopes) VALUES($1,'second-owner-token',$2,ARRAY['read']::text[]) RETURNING id::text`, otherUserID, tokenHash[:]).Scan(&otherTokenID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO mcp_approvals(user_id,token_id,host_id,tool,payload_sha256,expires_at) VALUES($1,$2,$3,'write_file',decode(repeat('11',32),'hex'),now()+interval '10 minutes')`, otherUserID, otherTokenID, otherHostID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO remote_jobs(id,user_id,host_id,command,status,started_at) VALUES('second-owner-job',$1,$2,'true','running',now())`, otherUserID, otherHostID); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	if err := f.handler.setSession(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/mcp/tokens", nil), otherUserID); err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	for _, item := range recorder.Result().Cookies() {
		if item.Name == "momken_session" {
			cookie = item
			break
		}
	}
	if cookie == nil {
		t.Fatal("session cookie was not created")
	}

	for _, route := range []struct {
		path string
		h    http.HandlerFunc
		want string
		not  string
	}{
		{"/api/v1/mcp/tokens", f.handler.listMCPTokens, "second-owner-token", "integration-token"},
		{"/api/v1/mcp/approvals", f.handler.listMCPApprovals, "second-owner-host", "integration-host"},
		{"/api/v1/jobs", f.handler.listWebJobs, "second-owner-job", ""},
	} {
		t.Run(route.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, route.path, nil)
			req.AddCookie(cookie)
			response := httptest.NewRecorder()
			f.handler.webSessionGuard(route.h).ServeHTTP(response, req)
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if !strings.Contains(response.Body.String(), route.want) || (route.not != "" && strings.Contains(response.Body.String(), route.not)) {
				t.Fatalf("response is not scoped to authenticated account: %s", response.Body.String())
			}
		})
	}
}
