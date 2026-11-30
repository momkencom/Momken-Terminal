package httpapi

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type approvalDriverState struct {
	mu      sync.Mutex
	status  string
	user    string
	token   string
	host    string
	tool    string
	hash    []byte
	revoked bool
}

type approvalConnector struct{ state *approvalDriverState }
type approvalConn struct{ state *approvalDriverState }

func (c approvalConnector) Connect(context.Context) (driver.Conn, error) {
	return approvalConn{state: c.state}, nil
}
func (c approvalConnector) Driver() driver.Driver       { return approvalDriver{} }
func (approvalDriver) Open(string) (driver.Conn, error) { return nil, errors.New("connector required") }

type approvalDriver struct{}

func (c approvalConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare not supported")
}
func (c approvalConn) Close() error { return nil }
func (c approvalConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions not supported")
}
func (c approvalConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if len(args) != 6 {
		return nil, errors.New("expected six scoped approval parameters")
	}
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	if stringArg(args[0]) != "approval-1" || stringArg(args[1]) != c.state.user || stringArg(args[2]) != c.state.token || stringArg(args[3]) != c.state.host || stringArg(args[4]) != c.state.tool || !bytesArg(args[5], c.state.hash) {
		return driver.RowsAffected(0), nil
	}
	if containsSQL(query, "SET status='expired'") {
		return driver.RowsAffected(0), nil
	}
	if containsSQL(query, "SET status='consumed'") && c.state.status == "approved" {
		c.state.status = "consumed"
		return driver.RowsAffected(1), nil
	}
	return driver.RowsAffected(0), nil
}

func stringArg(v driver.NamedValue) string { s, _ := v.Value.(string); return s }
func bytesArg(v driver.NamedValue, expected []byte) bool {
	got, ok := v.Value.([]byte)
	return ok && string(got) == string(expected)
}
func containsSQL(query, fragment string) bool {
	return len(query) >= len(fragment) && indexSQL(query, fragment)
}
func indexSQL(query, fragment string) bool {
	for i := 0; i+len(fragment) <= len(query); i++ {
		if query[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}

func TestConsumeMCPApprovalAllowsOnlyOneConcurrentConsumer(t *testing.T) {
	state := &approvalDriverState{status: "approved", user: "user-1", token: "token-1", host: "host-1", tool: "run_command", hash: []byte("payload-hash")}
	db := sql.OpenDB(approvalConnector{state: state})
	defer db.Close()
	h := &Handler{db: db}
	auth := mcpAuth{userID: state.user, tokenID: state.token}
	const attempts = 24
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	succeeded := 0
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := h.consumeMCPApproval(context.Background(), auth, "approval-1", state.host, state.tool, state.hash)
			if err == nil {
				mu.Lock()
				succeeded++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	if succeeded != 1 {
		t.Fatalf("exactly one concurrent consumer must succeed; got %d of %d", succeeded, attempts)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.status != "consumed" {
		t.Fatalf("approval status = %q, want consumed", state.status)
	}
}

func TestConsumeMCPApprovalRejectsDifferentAuthenticatedToken(t *testing.T) {
	state := &approvalDriverState{status: "approved", user: "user-1", token: "token-1", host: "host-1", tool: "run_command", hash: []byte("payload-hash")}
	db := sql.OpenDB(approvalConnector{state: state})
	defer db.Close()
	h := &Handler{db: db}
	err := h.consumeMCPApproval(context.Background(), mcpAuth{userID: state.user, tokenID: "other-token"}, "approval-1", state.host, state.tool, state.hash)
	if err == nil {
		t.Fatal("approval for another token must not be consumable")
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.status != "approved" {
		t.Fatalf("mismatched token changed approval status to %q", state.status)
	}
}

func TestRevokedMCPTokenCannotReachToolHandler(t *testing.T) {
	state := &approvalDriverState{revoked: true}
	db := sql.OpenDB(approvalConnector{state: state})
	defer db.Close()
	h := &Handler{db: db}
	called := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer mcp_revoked_token")
	rec := httptest.NewRecorder()
	h.authenticateMCP(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token status = %d, want 401", rec.Code)
	}
	if called {
		t.Fatal("revoked token reached the MCP tool handler")
	}
}

func (c approvalConn) QueryContext(_ context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	if !c.state.revoked {
		return nil, errors.New("unexpected token lookup for non-revoked fixture")
	}
	return approvalEmptyRows{}, nil
}

type approvalEmptyRows struct{}

func (approvalEmptyRows) Columns() []string {
	return []string{"id", "user_id", "scopes", "host_restrictions_enabled", "path_restrictions_enabled", "allowed_paths", "command_restrictions_enabled", "allowed_commands", "require_approval"}
}
func (approvalEmptyRows) Close() error              { return nil }
func (approvalEmptyRows) Next([]driver.Value) error { return io.EOF }
