package httpapi

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMCPBearerTokenParsing(t *testing.T) {
	cases := []struct {
		header, want string
		ok           bool
	}{{"Bearer mcp_abc123", "mcp_abc123", true}, {"bearer mcp_abc123", "mcp_abc123", true}, {"Basic abc", "", false}, {"Bearer ", "", false}, {"Bearer a b", "", false}}
	for _, tc := range cases {
		got, ok := bearerToken(tc.header)
		if got != tc.want || ok != tc.ok {
			t.Errorf("bearerToken(%q)=(%q,%v), want (%q,%v)", tc.header, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMCPScopesAreValidatedAndHierarchical(t *testing.T) {
	scopes, err := normalizeMCPScopes([]string{"exec"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasMCPScope(scopes, "read") || !hasMCPScope(scopes, "write") || !hasMCPScope(scopes, "exec") {
		t.Fatalf("exec scope should imply read and write: %v", scopes)
	}
	if _, err := normalizeMCPScopes([]string{"admin"}); err == nil {
		t.Fatal("unknown scope accepted")
	}
}

func TestMCPAdminKeyRequiredAndConstantTimeCompared(t *testing.T) {
	h := &Handler{mcpAdminKey: "0123456789abcdef0123456789abcdef"}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Momken-Admin-Key", h.mcpAdminKey)
	rec := httptest.NewRecorder()
	if !h.requireMCPAdmin(rec, req) {
		t.Fatal("valid admin key rejected")
	}
	req = httptest.NewRequest("GET", "/", nil)
	rec = httptest.NewRecorder()
	if h.requireMCPAdmin(rec, req) || rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key accepted or wrong status: %d", rec.Code)
	}
	h.mcpAdminKey = "short"
	req = httptest.NewRequest("GET", "/", nil)
	rec = httptest.NewRecorder()
	if h.requireMCPAdmin(rec, req) || rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("weak server key should disable management: %d", rec.Code)
	}
}

func TestMCPServerPublishesExpectedTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := (&Handler{}).newMCPServer(mcpAuth{userID: "test-user", scopes: []string{"read", "write", "exec"}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range result.Tools {
		names[tool.Name] = true
	}
	for _, name := range []string{"list_devices", "device_diagnostics", "list_files", "read_file", "write_file", "run_command"} {
		if !names[name] {
			t.Errorf("MCP tool %q not registered", name)
		}
	}
}

func TestMCPOriginGuardAllowsConfiguredPublicOriginBehindProxy(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "https://mcp.example.test"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Host = "127.0.0.1:8081"
	req.Header.Set("Origin", "https://mcp.example.test")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same public origin blocked: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Header.Set("Origin", "https://attacker.test")
	rec = httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross origin allowed: %d", rec.Code)
	}
}

func TestMCPOriginGuardRejectsCrossSiteFetchAndMalformedOrigin(t *testing.T) {
	h := &Handler{mcpPublicOrigin: "http://127.0.0.1:3000"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site fetch allowed: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8081/mcp", nil)
	req.Header.Set("Origin", "null")
	rec = httptest.NewRecorder()
	h.mcpOriginGuard(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("malformed origin allowed: %d", rec.Code)
	}
}
