package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOAuthConnectionsListAndDisconnectRevokeOnlyCurrentUsersGrant(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	f.handler.mcpPublicOrigin = "https://terminal.example"
	clientID := "oauth-disconnect-" + strings.ReplaceAll(f.email, "@", "-")
	createOAuthClient(t, f, clientID)
	otherClient := clientID + "-other"
	createOAuthClient(t, f, otherClient)
	var otherUserID string
	if err := f.db.QueryRow("INSERT INTO users(email,display_name) VALUES($1,'OAuth isolation test') RETURNING id::text", "oauth-isolation-"+strings.ReplaceAll(f.email, "@", "-")).Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.db.Exec("DELETE FROM users WHERE id=$1", otherUserID) })
	familyID := "11111111-1111-4111-8111-111111111111"
	otherFamily := "22222222-2222-4222-8222-222222222222"
	for _, v := range []struct{ client, family string }{{clientID, familyID}, {otherClient, otherFamily}} {
		if _, e := f.db.Exec("INSERT INTO oauth_refresh_tokens(token_hash,family_id,client_id,user_id,scopes,resource_uri,host_ids,expires_at) VALUES($1,$2,$3,$4,ARRAY['read']::text[],'https://terminal.example/mcp',ARRAY[$5::uuid],now()+interval '1 day')", hashToken(v.family), v.family, v.client, f.userID, f.hostID); e != nil {
			t.Fatal(e)
		}
		if _, e := f.db.Exec("INSERT INTO oauth_user_grants(family_id,user_id,client_id,scopes,host_ids) VALUES($1,$2,$3,ARRAY['read']::text[],ARRAY[$4::uuid])", v.family, f.userID, v.client, f.hostID); e != nil {
			t.Fatal(e)
		}
		if _, e := f.db.Exec("INSERT INTO mcp_tokens(user_id,name,token_hash,scopes,oauth_family_id) VALUES($1,$2,$3,ARRAY['read']::text[],$4)", f.userID, v.client, hashToken("access-"+v.family), v.family); e != nil {
			t.Fatal(e)
		}
	}
	codeHash := hashToken("pending-code-" + clientID)
	if _, err := f.db.Exec(`INSERT INTO oauth_authorization_codes(code_hash,client_id,user_id,redirect_uri,code_challenge,scopes,resource_uri,host_ids,expires_at) VALUES($1,$2,$3,'https://client.example/callback','challenge',ARRAY['read']::text[],'https://terminal.example/mcp',ARRAY[$4::uuid],now()+interval '2 minutes')`, codeHash, clientID, f.userID, f.hostID); err != nil {
		t.Fatalf("insert pending authorization code: %v", err)
	}
	otherUserFamily := "33333333-3333-4333-8333-333333333333"
	if _, err := f.db.Exec("INSERT INTO oauth_refresh_tokens(token_hash,family_id,client_id,user_id,scopes,resource_uri,host_ids,expires_at) VALUES($1,$2,$3,$4,ARRAY['read']::text[],'https://terminal.example/mcp','{}',now()+interval '1 day')", hashToken(otherUserFamily), otherUserFamily, clientID, otherUserID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("INSERT INTO oauth_user_grants(family_id,user_id,client_id,scopes,host_ids) VALUES($1,$2,$3,ARRAY['read']::text[],'{}')", otherUserFamily, otherUserID, clientID); err != nil {
		t.Fatal(err)
	}
	session := createOAuthWebSession(t, f)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/connections", nil)
	req.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	res := httptest.NewRecorder()
	f.handler.listOAuthConnections(res, req)
	if res.Code != 200 {
		t.Fatalf("list status=%d body=%s", res.Code, res.Body.String())
	}
	var items []struct {
		ClientID              string `json:"client_id"`
		AuthorizedDeviceCount int    `json:"authorized_device_count"`
	}
	if e := json.Unmarshal(res.Body.Bytes(), &items); e != nil || len(items) != 2 || items[0].AuthorizedDeviceCount != 1 || items[1].AuthorizedDeviceCount != 1 {
		t.Fatalf("items=%v err=%v", items, e)
	}
	del := httptest.NewRequest(http.MethodDelete, "/api/v1/oauth/connections/"+clientID, nil)
	del.SetPathValue("clientID", clientID)
	del.Header.Set("Origin", "https://terminal.example")
	del.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	out := httptest.NewRecorder()
	f.handler.disconnectOAuthConnection(out, del)
	if out.Code != http.StatusNoContent {
		t.Fatalf("disconnect status=%d body=%s", out.Code, out.Body.String())
	}
	var refresh, access, other int
	if e := f.db.QueryRow("SELECT count(*) FROM oauth_refresh_tokens WHERE client_id=$1 AND user_id=$2 AND revoked_at IS NOT NULL", clientID, f.userID).Scan(&refresh); e != nil {
		t.Fatal(e)
	}
	if e := f.db.QueryRow("SELECT count(*) FROM mcp_tokens WHERE oauth_family_id=$1 AND revoked_at IS NOT NULL", familyID).Scan(&access); e != nil {
		t.Fatal(e)
	}
	if e := f.db.QueryRow("SELECT count(*) FROM oauth_refresh_tokens WHERE client_id=$1 AND user_id=$2 AND revoked_at IS NULL", otherClient, f.userID).Scan(&other); e != nil {
		t.Fatal(e)
	}
	var pendingUsed bool
	if err := f.db.QueryRow("SELECT used_at IS NOT NULL FROM oauth_authorization_codes WHERE code_hash=$1", codeHash).Scan(&pendingUsed); err != nil {
		t.Fatal(err)
	}
	refreshRes, refreshBody := callOAuthRefresh(f.handler, clientID, familyID, "https://terminal.example/mcp")
	if refreshRes.Code != http.StatusBadRequest || refreshBody.Error != "invalid_grant" {
		t.Fatalf("disconnected refresh token was accepted: status=%d body=%s", refreshRes.Code, refreshRes.Body.String())
	}
	var otherUserStillActive int
	if err := f.db.QueryRow("SELECT count(*) FROM oauth_refresh_tokens WHERE family_id=$1 AND revoked_at IS NULL", otherUserFamily).Scan(&otherUserStillActive); err != nil {
		t.Fatal(err)
	}
	if refresh != 1 || access != 1 || other != 1 || !pendingUsed || otherUserStillActive != 1 {
		t.Fatalf("refresh=%d access=%d other=%d", refresh, access, other)
	}
	again := httptest.NewRequest(http.MethodDelete, "/api/v1/oauth/connections/"+clientID, nil)
	again.SetPathValue("clientID", clientID)
	again.Header.Set("Origin", "https://terminal.example")
	again.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	againRes := httptest.NewRecorder()
	f.handler.disconnectOAuthConnection(againRes, again)
	if againRes.Code != 204 {
		t.Fatalf("repeat status=%d", againRes.Code)
	}
	var clients int
	if e := f.db.QueryRow("SELECT count(*) FROM oauth_clients WHERE client_id=$1", clientID).Scan(&clients); e != nil {
		t.Fatal(e)
	}
	if clients != 1 {
		t.Fatalf("global client deleted: %d", clients)
	}
}
func TestOAuthDisconnectRejectsCrossOriginAndUnauthenticatedRequests(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	f.handler.mcpPublicOrigin = "https://terminal.example"
	for _, v := range []struct {
		name, origin, cookie string
		want                 int
	}{{"cross-origin", "https://attacker.example", "invalid", 403}, {"missing-session", "https://terminal.example", "", 401}} {
		t.Run(v.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodDelete, "/api/v1/oauth/connections/client", nil)
			req.SetPathValue("clientID", "client")
			req.Header.Set("Origin", v.origin)
			if v.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "momken_session", Value: v.cookie})
			}
			res := httptest.NewRecorder()
			f.handler.disconnectOAuthConnection(res, req)
			if res.Code != v.want {
				t.Fatalf("status=%d want=%d body=%s", res.Code, v.want, res.Body.String())
			}
		})
	}
}

func TestOAuthIssueTokensPersistsConnectedAppWithoutOfflineAccess(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	f.handler.mcpPublicOrigin = "https://terminal.example"
	clientID := "oauth-no-offline-" + strings.ReplaceAll(f.email, "@", "-")
	createOAuthClient(t, f, clientID)
	familyID := "44444444-4444-4444-8444-444444444444"
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	accessToken, refreshToken, err := f.handler.issueOAuthTokens(t.Context(), tx, f.userID, clientID, familyID, "https://terminal.example/mcp", []string{"read", "write", "exec"}, []string{f.hostID})
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("issue OAuth tokens: %v", err)
	}
	if refreshToken != "" {
		_ = tx.Rollback()
		t.Fatalf("unexpected refresh token without offline_access")
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(accessToken, "mcp_") {
		t.Fatalf("unexpected access token prefix")
	}
	var grants, refreshRows int
	if err := f.db.QueryRow("SELECT count(*) FROM oauth_user_grants WHERE family_id=$1 AND revoked_at IS NULL", familyID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow("SELECT count(*) FROM oauth_refresh_tokens WHERE family_id=$1", familyID).Scan(&refreshRows); err != nil {
		t.Fatal(err)
	}
	if grants != 1 || refreshRows != 0 {
		t.Fatalf("grant rows=%d refresh rows=%d", grants, refreshRows)
	}
	session := createOAuthWebSession(t, f)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/connections", nil)
	req.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	res := httptest.NewRecorder()
	f.handler.listOAuthConnections(res, req)
	var connections []struct {
		ClientID    string `json:"client_id"`
		DeviceCount int    `json:"authorized_device_count"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &connections); err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusOK || len(connections) != 1 || connections[0].ClientID != clientID || connections[0].DeviceCount != 1 {
		t.Fatalf("connection was not listed: status=%d items=%+v body=%s", res.Code, connections, res.Body.String())
	}
	disconnectReq := httptest.NewRequest(http.MethodDelete, "/api/v1/oauth/connections/"+clientID, nil)
	disconnectReq.SetPathValue("clientID", clientID)
	disconnectReq.Header.Set("Origin", "https://terminal.example")
	disconnectReq.AddCookie(&http.Cookie{Name: "momken_session", Value: session})
	disconnectRes := httptest.NewRecorder()
	f.handler.disconnectOAuthConnection(disconnectRes, disconnectReq)
	if disconnectRes.Code != http.StatusNoContent {
		t.Fatalf("disconnect status=%d body=%s", disconnectRes.Code, disconnectRes.Body.String())
	}
	var revokedGrant, revokedAccess int
	if err := f.db.QueryRow("SELECT count(*) FROM oauth_user_grants WHERE family_id=$1 AND revoked_at IS NOT NULL", familyID).Scan(&revokedGrant); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow("SELECT count(*) FROM mcp_tokens WHERE oauth_family_id=$1 AND revoked_at IS NOT NULL", familyID).Scan(&revokedAccess); err != nil {
		t.Fatal(err)
	}
	if revokedGrant != 1 || revokedAccess != 1 {
		t.Fatalf("no-offline disconnect revoked grant=%d access=%d", revokedGrant, revokedAccess)
	}
}
