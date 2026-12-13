package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPKCERequiresCorrectS256Verifier(t *testing.T) {
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if !validPKCE(verifier, challenge) {
		t.Fatal("valid S256 verifier was rejected")
	}
	if validPKCE(verifier+"x", challenge) {
		t.Fatal("mismatched verifier was accepted")
	}
	if validPKCE("short", challenge) {
		t.Fatal("short verifier was accepted")
	}
}

func TestOAuthRedirectOnlyAllowsHTTPSOrLoopbackHTTP(t *testing.T) {
	allowed := []string{"https://client.example/callback", "http://localhost:1455/callback", "http://127.0.0.1:3333/callback", "http://[::1]:3333/callback"}
	for _, uri := range allowed {
		if !validOAuthRedirect(uri) {
			t.Errorf("expected redirect to be allowed: %s", uri)
		}
	}
	rejected := []string{"http://client.example/callback", "https://user:pass@example.com/callback", "https://example.com/callback#fragment", "javascript:alert(1)", "file:///tmp/callback"}
	for _, uri := range rejected {
		if validOAuthRedirect(uri) {
			t.Errorf("expected redirect to be rejected: %s", uri)
		}
	}
}

func TestOAuthMetadataAdvertisesRefreshTokensAndOfflineAccess(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://terminal.momken.com"}
	r := httptest.NewRequest("GET", "/.well-known/oauth-authorization-server", nil)
	w := httptest.NewRecorder()
	h.oauthMetadata(w, r)
	if w.Code != 200 {
		t.Fatalf("metadata status = %d", w.Code)
	}
	var metadata struct {
		GrantTypes []string `json:"grant_types_supported"`
		Scopes     []string `json:"scopes_supported"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &metadata); err != nil {
		t.Fatal(err)
	}
	if !containsString(metadata.GrantTypes, "refresh_token") {
		t.Fatal("OAuth metadata must advertise refresh_token grant")
	}
	if !containsString(metadata.Scopes, "offline_access") {
		t.Fatal("OAuth metadata must advertise offline_access scope")
	}
}

func TestNormalizeOAuthScopeDefaultsToReadOnly(t *testing.T) {
	got := normalizeOAuthScope("")
	if len(got) != 1 || got[0] != "read" {
		t.Fatalf("empty OAuth scope must default to read-only, got %v", got)
	}
}

func TestNormalizeOAuthScopePreservesRequestedCapabilities(t *testing.T) {
	got := normalizeOAuthScope("read offline_access")
	if len(got) != 2 || !containsString(got, "read") || !containsString(got, "offline_access") || containsString(got, "write") || containsString(got, "exec") {
		t.Fatalf("OAuth scopes were broadened: %v", got)
	}
	if !validOAuthScopes("read write exec offline_access") || validOAuthScopes("read admin") {
		t.Fatal("OAuth scope validation accepted unsupported or rejected supported scopes")
	}
}

func TestOAuthMCPScopesDoNotEscalateRequestedCapabilities(t *testing.T) {
	got, err := oauthMCPScopes([]string{"read", "offline_access"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "read" {
		t.Fatalf("read-only OAuth grant gained extra MCP capabilities: %v", got)
	}
	got, err = oauthMCPScopes([]string{"exec"})
	if err != nil || !containsString(got, "exec") || !containsString(got, "write") || !containsString(got, "read") {
		t.Fatalf("explicit exec scope should retain the documented hierarchy: %v, %v", got, err)
	}
	got, err = oauthMCPScopes([]string{"offline_access"})
	if err != nil || len(got) != 0 {
		t.Fatalf("refresh-only OAuth grant must not receive MCP tool access: %v, %v", got, err)
	}
}

func TestOAuthRegisterInputAcceptsStandardDynamicRegistrationMetadata(t *testing.T) {
	payload := `{"client_name":"ChatGPT","redirect_uris":["https://chatgpt.com/oauth/callback"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"],"application_type":"web","scope":"read offline_access","client_uri":"https://chatgpt.com"}`
	var input oauthRegisterInput
	d := json.NewDecoder(strings.NewReader(payload))
	d.DisallowUnknownFields()
	if err := d.Decode(&input); err != nil {
		t.Fatalf("standard OAuth dynamic registration metadata was rejected: %v", err)
	}
	if input.TokenEndpointAuthMethod != "none" || !containsString(input.GrantTypes, "refresh_token") || input.ApplicationType != "web" {
		t.Fatalf("OAuth registration metadata was not decoded: %+v", input)
	}
}

func TestSameOriginWebRequestRequiresTrustedOriginOrReferer(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://terminal.example"}
	tests := []struct {
		name, origin, referer, fetchSite string
		want                             bool
	}{
		{name: "matching origin", origin: "https://terminal.example", want: true},
		{name: "matching referer", referer: "https://terminal.example/settings", want: true},
		{name: "cross origin", origin: "https://attacker.example", want: false},
		{name: "null origin", origin: "null", want: false},
		{name: "missing origin evidence", want: false},
		{name: "cross site fetch", origin: "https://terminal.example", fetchSite: "cross-site", want: false},
		{name: "origin with credentials", origin: "https://user@terminal.example", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://127.0.0.1:8081/api/v1/auth/logout", nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			if tt.referer != "" {
				r.Header.Set("Referer", tt.referer)
			}
			if tt.fetchSite != "" {
				r.Header.Set("Sec-Fetch-Site", tt.fetchSite)
			}
			if got := h.sameOriginWebRequest(r); got != tt.want {
				t.Fatalf("sameOriginWebRequest()=%v want %v", got, tt.want)
			}
		})
	}
}

func TestCookieAuthenticatedStateChangesRejectCrossOriginRequests(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://terminal.example"}
	tests := []struct {
		name    string
		handler http.HandlerFunc
		path    string
	}{
		{name: "logout", handler: h.logout, path: "/api/v1/auth/logout"},
		{name: "OAuth consent", handler: h.oauthAuthorize, path: "/oauth/authorize"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", tt.path, strings.NewReader("approve=yes"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", "https://attacker.example")
			r.AddCookie(&http.Cookie{Name: "momken_session", Value: "not-a-real-session"})
			w := httptest.NewRecorder()
			tt.handler(w, r)
			if w.Code != http.StatusForbidden {
				t.Fatalf("cross-origin request status=%d, want %d; body=%s", w.Code, http.StatusForbidden, w.Body.String())
			}
		})
	}
}
