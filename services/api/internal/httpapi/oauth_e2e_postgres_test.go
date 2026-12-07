package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func createOAuthWebSession(t *testing.T, f *postgresApprovalFixture) string {
	t.Helper()
	cookie, err := randomURLToken(32)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO web_sessions(id_hash,user_id,expires_at) VALUES($1,$2,now()+interval '10 minutes')`, hashToken(cookie), f.userID); err != nil {
		t.Fatalf("create web session: %v", err)
	}
	return cookie
}

func createOAuthClient(t *testing.T, f *postgresApprovalFixture, clientID string) {
	t.Helper()
	if _, err := f.db.Exec(`INSERT INTO oauth_clients(client_id,client_name,redirect_uris) VALUES($1,'E2E OAuth client',ARRAY['https://client.example/callback'])`, clientID); err != nil {
		t.Fatalf("create OAuth client: %v", err)
	}
}

func TestOAuthAuthorizationCodePKCEToMCPToolsListEndToEnd(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	f.handler.mcpPublicOrigin = "https://terminal.example"
	clientID := "oauth-e2e-" + strings.ReplaceAll(f.email, "@", "-")
	createOAuthClient(t, f, clientID)
	session := createOAuthWebSession(t, f)
	const redirectURI = "https://client.example/callback"
	const resource = "https://terminal.example/mcp"
	const state = "csrf-state-e2e-123"
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	query := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURI},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
		"resource": {resource}, "scope": {"read write exec offline_access"}, "state": {state},
	}
	consentReq := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+query.Encode(), nil)
	consentReq.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	consentRes := httptest.NewRecorder()
	f.handler.oauthAuthorizeHandler(consentRes, consentReq)
	if consentRes.Code != http.StatusOK || !strings.Contains(consentRes.Body.String(), "E2E OAuth client") || !strings.Contains(consentRes.Body.String(), f.hostID) {
		t.Fatalf("consent page failed to render: status=%d body=%s", consentRes.Code, consentRes.Body.String())
	}

	approve := url.Values{
		"approve": {"yes"}, "client_id": {clientID}, "redirect_uri": {redirectURI},
		"code_challenge": {challenge}, "resource": {resource}, "state": {state},
		"scope": {"read write exec offline_access"}, "host_ids": {f.hostID},
	}
	approveReq := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(approve.Encode()))
	approveReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approveReq.Header.Set("Origin", "https://terminal.example")
	approveReq.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	approveRes := httptest.NewRecorder()
	f.handler.oauthAuthorizeHandler(approveRes, approveReq)
	if approveRes.Code != http.StatusFound {
		t.Fatalf("approval failed: status=%d body=%s", approveRes.Code, approveRes.Body.String())
	}
	location, err := url.Parse(approveRes.Header().Get("Location"))
	if err != nil {
		t.Fatalf("invalid callback location: %v", err)
	}
	if location.Scheme+"://"+location.Host+location.Path != redirectURI || location.Query().Get("state") != state || location.Query().Get("code") == "" {
		t.Fatalf("callback did not preserve exact redirect and state: %s", location)
	}
	code := location.Query().Get("code")

	bad, badBody := callOAuthCodeGrant(f.handler, clientID, code, redirectURI, "wrong-verifier", resource)
	if bad.Code != http.StatusBadRequest || badBody.Error != "invalid_grant" {
		t.Fatalf("wrong PKCE verifier accepted: %d %s", bad.Code, bad.Body.String())
	}
	good, tokens := callOAuthCodeGrant(f.handler, clientID, code, redirectURI, verifier, resource)
	if good.Code != http.StatusOK || !strings.HasPrefix(tokens.AccessToken, "mcp_") || tokens.RefreshToken == "" {
		t.Fatalf("code exchange failed: status=%d body=%s", good.Code, good.Body.String())
	}

	// The issued access token must authenticate against the actual MCP HTTP
	// endpoint, not merely be present in the database.
	mcpReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	mcpReq.Host = "terminal.example"
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpReq.Header.Set("Accept", "application/json, text/event-stream")
	mcpReq.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	mcpReq.Header.Set("Origin", "https://terminal.example")
	mcpRes := httptest.NewRecorder()
	f.handler.mcpEndpoint().ServeHTTP(mcpRes, mcpReq)
	if mcpRes.Code != http.StatusOK || !strings.Contains(mcpRes.Body.String(), "hosts_list") {
		t.Fatalf("issued token could not call MCP tools/list: status=%d body=%s", mcpRes.Code, mcpRes.Body.String())
	}
	if !strings.Contains(mcpRes.Body.String(), `"securitySchemes"`) || !strings.Contains(mcpRes.Body.String(), `"type":"oauth2"`) {
		t.Fatalf("OAuth-authenticated tools/list omitted per-tool OAuth security metadata: %s", mcpRes.Body.String())
	}

	// A reverse proxy terminates TLS and forwards the public Host header to
	// this loopback-bound API. The MCP SDK's localhost DNS-rebinding guard must
	// not reject that trusted public host when our explicit host/origin guard
	// validates it.
	proxy := httptest.NewServer(f.handler.mcpEndpoint())
	defer proxy.Close()
	proxyReq, err := http.NewRequest(http.MethodPost, proxy.URL, strings.NewReader(`{"jsonrpc":"2.0","id":11,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	proxyReq.Host = "terminal.example"
	proxyReq.Header.Set("Content-Type", "application/json")
	proxyReq.Header.Set("Accept", "application/json, text/event-stream")
	proxyReq.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	proxyReq.Header.Set("Origin", "https://terminal.example")
	proxyRes, err := http.DefaultClient.Do(proxyReq)
	if err != nil {
		t.Fatalf("reverse-proxy MCP request failed: %v", err)
	}
	proxyBody, _ := io.ReadAll(proxyRes.Body)
	proxyRes.Body.Close()
	if proxyRes.StatusCode != http.StatusOK || !strings.Contains(string(proxyBody), "hosts_list") {
		t.Fatalf("trusted public Host header was rejected behind loopback proxy: status=%d body=%s", proxyRes.StatusCode, proxyBody)
	}

	rotatedRes, rotated := callOAuthRefresh(f.handler, clientID, tokens.RefreshToken, resource)
	if rotatedRes.Code != http.StatusOK || rotated.AccessToken == "" || rotated.RefreshToken == "" {
		t.Fatalf("end-to-end refresh failed: status=%d body=%s", rotatedRes.Code, rotatedRes.Body.String())
	}
	refreshedMCPReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	refreshedMCPReq.Host = "terminal.example"
	refreshedMCPReq.Header.Set("Content-Type", "application/json")
	refreshedMCPReq.Header.Set("Accept", "application/json, text/event-stream")
	refreshedMCPReq.Header.Set("Authorization", "Bearer "+rotated.AccessToken)
	refreshedMCPReq.Header.Set("Origin", "https://terminal.example")
	refreshedMCPRes := httptest.NewRecorder()
	f.handler.mcpEndpoint().ServeHTTP(refreshedMCPRes, refreshedMCPReq)
	if refreshedMCPRes.Code != http.StatusOK || !strings.Contains(refreshedMCPRes.Body.String(), "hosts_list") {
		t.Fatalf("rotated access token could not call MCP: status=%d body=%s", refreshedMCPRes.Code, refreshedMCPRes.Body.String())
	}
	// Deleting an authorized device invalidates its OAuth grant family.
	if _, err := f.db.Exec(`DELETE FROM hosts WHERE id=$1 AND user_id=$2`, f.hostID, f.userID); err != nil {
		t.Fatalf("delete authorized device: %v", err)
	}
	staleRefresh, staleRefreshBody := callOAuthRefresh(f.handler, clientID, rotated.RefreshToken, resource)
	if staleRefresh.Code != http.StatusBadRequest || staleRefreshBody.Error != "invalid_grant" {
		t.Fatalf("refresh with deleted device grant was accepted: %d %s", staleRefresh.Code, staleRefresh.Body.String())
	}
	// Replaying the consumed refresh token must revoke every access token in
	// this family, including both the original and just-rotated credentials.
	replayRefresh, replayRefreshBody := callOAuthRefresh(f.handler, clientID, tokens.RefreshToken, resource)
	if replayRefresh.Code != http.StatusBadRequest || replayRefreshBody.Error != "invalid_grant" {
		t.Fatalf("refresh-token replay was accepted: %d %s", replayRefresh.Code, replayRefresh.Body.String())
	}
	for _, access := range []string{tokens.AccessToken, rotated.AccessToken} {
		deniedReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`))
		deniedReq.Host = "terminal.example"
		deniedReq.Header.Set("Content-Type", "application/json")
		deniedReq.Header.Set("Accept", "application/json, text/event-stream")
		deniedReq.Header.Set("Authorization", "Bearer "+access)
		deniedReq.Header.Set("Origin", "https://terminal.example")
		deniedRes := httptest.NewRecorder()
		f.handler.mcpEndpoint().ServeHTTP(deniedRes, deniedReq)
		if deniedRes.Code != http.StatusUnauthorized {
			t.Fatalf("family access token remained active after replay: status=%d body=%s", deniedRes.Code, deniedRes.Body.String())
		}
	}

	replay, replayBody := callOAuthCodeGrant(f.handler, clientID, code, redirectURI, verifier, resource)
	if replay.Code != http.StatusBadRequest || replayBody.Error != "invalid_grant" {
		t.Fatalf("authorization code replay accepted: %d %s", replay.Code, replay.Body.String())
	}
	var usedAt time.Time
	if err := f.db.QueryRow(`SELECT used_at FROM oauth_authorization_codes WHERE code_hash=$1`, hashToken(code)).Scan(&usedAt); err != nil || usedAt.IsZero() {
		t.Fatalf("authorization code was not consumed: used_at=%v err=%v", usedAt, err)
	}
}

func callOAuthCodeGrant(h *Handler, clientID, code, redirectURI, verifier, resource string) (*httptest.ResponseRecorder, oauthTokenResponse) {
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code}, "redirect_uri": {redirectURI}, "code_verifier": {verifier}, "resource": {resource}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.oauthToken(w, req)
	var body oauthTokenResponse
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w, body
}

func TestLogoutDeletesServerSideWebSession(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	f.handler.mcpPublicOrigin = "https://terminal.example"
	session := createOAuthWebSession(t, f)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Origin", "https://terminal.example")
	req.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	res := httptest.NewRecorder()
	f.handler.logout(res, req)
	if res.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d body=%s", res.Code, res.Body.String())
	}
	var count int
	if err := f.db.QueryRow(`SELECT count(*) FROM web_sessions WHERE id_hash=$1`, hashToken(session)).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("logout left %d server-side sessions active", count)
	}
	if len(res.Result().Cookies()) == 0 || res.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("logout did not expire the session cookie")
	}
}

func TestSetSessionUsesThirtyDayLifetime(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	res := httptest.NewRecorder()
	if err := f.handler.setSession(res, req, f.userID); err != nil {
		t.Fatalf("set session: %v", err)
	}
	cookies := res.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("session cookies = %d, want 1", len(cookies))
	}
	const expectedSeconds = 30 * 24 * 60 * 60
	if cookies[0].MaxAge != expectedSeconds {
		t.Fatalf("session cookie MaxAge = %d, want %d seconds (30 days)", cookies[0].MaxAge, expectedSeconds)
	}
	var expiresAt time.Time
	if err := f.db.QueryRow(`SELECT expires_at FROM web_sessions WHERE id_hash=$1`, hashToken(cookies[0].Value)).Scan(&expiresAt); err != nil {
		t.Fatalf("read persisted session expiry: %v", err)
	}
	remaining := time.Until(expiresAt)
	if remaining < 29*24*time.Hour || remaining > 30*24*time.Hour {
		t.Fatalf("persisted session lifetime = %s, want approximately 30 days", remaining)
	}
}
