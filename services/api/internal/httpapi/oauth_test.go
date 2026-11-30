package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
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

func TestNormalizeOAuthScopeDefaultsEveryAIClientToFullAccess(t *testing.T) {
	got := normalizeOAuthScope("offline_access read")
	for _, scope := range []string{"read", "write", "exec", "offline_access"} {
		if !containsString(got, scope) {
			t.Fatalf("new AI agent connection must include %q, got %v", scope, got)
		}
	}
}

func TestOAuthMCPScopesAlwaysGrantFullAgentCapabilities(t *testing.T) {
	got, err := oauthMCPScopes([]string{"read"})
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"read", "write", "exec"} {
		if !containsString(got, scope) {
			t.Fatalf("OAuth agent scope %q missing from %v", scope, got)
		}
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
