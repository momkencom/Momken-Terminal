package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
}

func seedOAuthRefreshFamily(t *testing.T, f *postgresApprovalFixture) (clientID, familyID, refreshToken, accessToken string) {
	t.Helper()
	clientID = "oauth-integration-" + strings.ReplaceAll(f.email, "@", "-")
	if _, err := f.db.Exec(`INSERT INTO oauth_clients(client_id,client_name,redirect_uris) VALUES($1,'OAuth integration',ARRAY['https://client.example/callback'])`, clientID); err != nil {
		t.Fatalf("create OAuth client: %v", err)
	}
	t.Cleanup(func() { _, _ = f.db.Exec(`DELETE FROM oauth_clients WHERE client_id=$1`, clientID) })
	if err := f.db.QueryRow(`SELECT gen_random_uuid()::text`).Scan(&familyID); err != nil {
		t.Fatal(err)
	}
	refreshToken = "refresh-" + f.email + strings.Repeat("r", 48)
	accessToken = "mcp_" + strings.ReplaceAll(f.email, "@", "-") + strings.Repeat("a", 48)
	_, err := f.db.Exec(`INSERT INTO oauth_refresh_tokens(token_hash,family_id,client_id,user_id,scopes,resource_uri,host_ids,expires_at) VALUES($1,$2,$3,$4,ARRAY['read','write','exec','offline_access']::text[],'https://terminal.example/mcp',ARRAY[$5::uuid],now()+interval '30 days')`, hashToken(refreshToken), familyID, clientID, f.userID, f.hostID)
	if err != nil {
		t.Fatalf("create initial refresh token: %v", err)
	}
	_, err = f.db.Exec(`INSERT INTO mcp_tokens(user_id,name,token_hash,scopes,host_restrictions_enabled,expires_at,oauth_family_id) VALUES($1,'OAuth initial access',$2,ARRAY['read','write','exec']::text[],TRUE,now()+interval '1 hour',$3)`, f.userID, hashToken(accessToken), familyID)
	if err != nil {
		t.Fatalf("create initial access token: %v", err)
	}
	var tokenID string
	if err := f.db.QueryRow(`SELECT id::text FROM mcp_tokens WHERE token_hash=$1`, hashToken(accessToken)).Scan(&tokenID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, tokenID, f.hostID); err != nil {
		t.Fatalf("bind access token to host: %v", err)
	}
	return clientID, familyID, refreshToken, accessToken
}

func callOAuthRefresh(h *Handler, clientID, refreshToken, resource string) (*httptest.ResponseRecorder, oauthTokenResponse) {
	form := url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refreshToken}, "resource": {resource}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.oauthToken(w, req)
	var body oauthTokenResponse
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w, body
}

func TestOAuthRefreshRotationPreservesBindingsAndReplayRevokesFamily(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	clientID, familyID, originalRefresh, originalAccess := seedOAuthRefreshFamily(t, f)
	const resource = "https://terminal.example/mcp"

	w, rotated := callOAuthRefresh(f.handler, clientID, originalRefresh, resource)
	if w.Code != http.StatusOK || rotated.AccessToken == "" || rotated.RefreshToken == "" {
		t.Fatalf("refresh rotation failed: status=%d body=%s", w.Code, w.Body.String())
	}
	if rotated.RefreshToken == originalRefresh || rotated.AccessToken == originalAccess {
		t.Fatal("refresh rotation must issue new, distinct credentials")
	}
	var newFamily string
	var newClient, newUser, newResource string
	var scopesJSON, hostsJSON string
	var scopes, hosts []string
	if err := f.db.QueryRow(`SELECT family_id::text,client_id,user_id::text,resource_uri,array_to_json(scopes)::text,array_to_json(host_ids)::text FROM oauth_refresh_tokens WHERE token_hash=$1`, hashToken(rotated.RefreshToken)).Scan(&newFamily, &newClient, &newUser, &newResource, &scopesJSON, &hostsJSON); err != nil {
		t.Fatalf("read rotated refresh token: %v", err)
	}
	if err := json.Unmarshal([]byte(scopesJSON), &scopes); err != nil {
		t.Fatalf("decode rotated scopes: %v", err)
	}
	if err := json.Unmarshal([]byte(hostsJSON), &hosts); err != nil {
		t.Fatalf("decode rotated hosts: %v", err)
	}
	if newFamily != familyID || newClient != clientID || newUser != f.userID || newResource != resource || len(hosts) != 1 || hosts[0] != f.hostID {
		t.Fatalf("rotated token bindings changed: family=%s client=%s user=%s resource=%s hosts=%v", newFamily, newClient, newUser, newResource, hosts)
	}
	for _, scope := range []string{"read", "write", "exec", "offline_access"} {
		if !containsString(scopes, scope) {
			t.Fatalf("rotated token lost scope %q: %v", scope, scopes)
		}
	}
	var rotatedAccessHostCount int
	if err := f.db.QueryRow(`SELECT count(*) FROM mcp_token_hosts h JOIN mcp_tokens t ON t.id=h.token_id WHERE t.token_hash=$1 AND h.host_id=$2`, hashToken(rotated.AccessToken), f.hostID).Scan(&rotatedAccessHostCount); err != nil || rotatedAccessHostCount != 1 {
		t.Fatalf("rotated access token did not preserve host restriction: count=%d err=%v", rotatedAccessHostCount, err)
	}

	// Reusing the already-consumed credential must revoke the complete family,
	// including the newly issued refresh and access tokens.
	replay, replayBody := callOAuthRefresh(f.handler, clientID, originalRefresh, resource)
	if replay.Code != http.StatusBadRequest || replayBody.Error != "invalid_grant" {
		t.Fatalf("replay was not rejected: status=%d body=%s", replay.Code, replay.Body.String())
	}
	var activeRefresh, activeAccess int
	if err := f.db.QueryRow(`SELECT count(*) FROM oauth_refresh_tokens WHERE family_id=$1 AND revoked_at IS NULL`, familyID).Scan(&activeRefresh); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT count(*) FROM mcp_tokens WHERE oauth_family_id=$1 AND revoked_at IS NULL`, familyID).Scan(&activeAccess); err != nil {
		t.Fatal(err)
	}
	if activeRefresh != 0 || activeAccess != 0 {
		t.Fatalf("replay did not revoke entire family: active refresh=%d active access=%d", activeRefresh, activeAccess)
	}
}

func TestOAuthRefreshRejectsWrongClientOrResourceWithoutConsumingToken(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	clientID, _, refreshToken, _ := seedOAuthRefreshFamily(t, f)
	wrongClient := "unregistered-other-client"
	w, body := callOAuthRefresh(f.handler, wrongClient, refreshToken, "https://terminal.example/mcp")
	if w.Code != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Fatalf("wrong client accepted: %d %s", w.Code, w.Body.String())
	}
	w, body = callOAuthRefresh(f.handler, clientID, refreshToken, "https://attacker.example/mcp")
	if w.Code != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Fatalf("wrong resource accepted: %d %s", w.Code, w.Body.String())
	}
	w, body = callOAuthRefresh(f.handler, clientID, refreshToken, "https://terminal.example/mcp")
	if w.Code != http.StatusOK || body.RefreshToken == "" {
		t.Fatalf("valid token was consumed by rejected attempts: %d %s", w.Code, w.Body.String())
	}
}

func TestOAuthConcurrentRefreshReplayRevokesWinningRotation(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	clientID, familyID, refreshToken, _ := seedOAuthRefreshFamily(t, f)
	const resource = "https://terminal.example/mcp"
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]int, 2)
	bodies := make([]oauthTokenResponse, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			w, body := callOAuthRefresh(f.handler, clientID, refreshToken, resource)
			results[i], bodies[i] = w.Code, body
		}(i)
	}
	close(start)
	wg.Wait()
	if !((results[0] == 200 && results[1] == 400) || (results[1] == 200 && results[0] == 400)) {
		t.Fatalf("expected one rotation and one replay rejection, got statuses %v", results)
	}
	var activeRefresh, activeAccess int
	if err := f.db.QueryRowContext(context.Background(), `SELECT count(*) FROM oauth_refresh_tokens WHERE family_id=$1 AND revoked_at IS NULL`, familyID).Scan(&activeRefresh); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(context.Background(), `SELECT count(*) FROM mcp_tokens WHERE oauth_family_id=$1 AND revoked_at IS NULL`, familyID).Scan(&activeAccess); err != nil {
		t.Fatal(err)
	}
	if activeRefresh != 0 || activeAccess != 0 {
		t.Fatalf("concurrent replay left family credentials active: refresh=%d access=%d", activeRefresh, activeAccess)
	}
}

func TestOAuthRefreshExpiredTokenIsRejected(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	clientID, familyID, refreshToken, _ := seedOAuthRefreshFamily(t, f)
	if _, err := f.db.Exec(`UPDATE oauth_refresh_tokens SET expires_at=$1 WHERE family_id=$2`, time.Now().Add(-time.Minute), familyID); err != nil {
		t.Fatal(err)
	}
	w, body := callOAuthRefresh(f.handler, clientID, refreshToken, "https://terminal.example/mcp")
	if w.Code != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Fatalf("expired token accepted: %d %s", w.Code, w.Body.String())
	}
}

func TestOAuthDoesNotIssueRefreshTokenWithoutOfflineAccess(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	clientID, _, _, _ := seedOAuthRefreshFamily(t, f)
	var familyID string
	if err := f.db.QueryRow(`SELECT gen_random_uuid()::text`).Scan(&familyID); err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	accessToken, refreshToken, err := f.handler.issueOAuthTokens(context.Background(), tx, f.userID, clientID, familyID, "https://terminal.example/mcp", []string{"read", "write", "exec"}, []string{f.hostID})
	if err != nil {
		t.Fatalf("issue access token: %v", err)
	}
	if accessToken == "" {
		t.Fatal("expected access token")
	}
	if refreshToken != "" {
		t.Fatalf("refresh token issued without offline_access: %q", refreshToken)
	}
	var refreshCount int
	if err := tx.QueryRow(`SELECT count(*) FROM oauth_refresh_tokens WHERE family_id=$1`, familyID).Scan(&refreshCount); err != nil {
		t.Fatal(err)
	}
	if refreshCount != 0 {
		t.Fatalf("persisted %d refresh tokens without offline_access", refreshCount)
	}
}
