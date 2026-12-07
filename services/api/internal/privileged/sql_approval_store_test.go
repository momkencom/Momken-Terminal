package privileged

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
)

type approvalConnector struct{ state *approvalDriverState }
type approvalDriverState struct {
	rows  int64
	err   error
	query string
	args  []driver.NamedValue
}
type approvalConn struct{ state *approvalDriverState }
type approvalDriver struct{}

func (c approvalConnector) Connect(context.Context) (driver.Conn, error) {
	return approvalConn{c.state}, nil
}
func (c approvalConnector) Driver() driver.Driver          { return approvalDriver{} }
func (approvalDriver) Open(string) (driver.Conn, error)    { return nil, errors.New("connector required") }
func (c approvalConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not supported") }
func (c approvalConn) Close() error                        { return nil }
func (c approvalConn) Begin() (driver.Tx, error)           { return nil, errors.New("not supported") }
func (c approvalConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.state.query, c.state.args = query, args
	if c.state.err != nil {
		return nil, c.state.err
	}
	return driver.RowsAffected(c.state.rows), nil
}

func testApprovalBinding() ApprovalBinding {
	return ApprovalBinding{UserID: "user-1", DeviceID: "device-1", ActorID: "token-1", Operation: "systemd.unit.restart", ArgumentsSHA256: strings.Repeat("a", 64), PolicyVersion: 9}
}

func TestSQLApprovalVerifierConsumesExactBoundApprovalOnce(t *testing.T) {
	state := &approvalDriverState{rows: 1}
	db := sql.OpenDB(approvalConnector{state})
	defer db.Close()
	if err := (SQLApprovalVerifier{DB: db}).Consume("approval-1", testApprovalBinding()); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"user_id=$2", "host_id=$3", "token_id=$4", "tool=$5", "privileged_operation=$5", "privileged_arguments_sha256=$6", "privileged_policy_version=$7", "status='approved'", "consumed_at IS NULL"} {
		if !strings.Contains(state.query, part) {
			t.Errorf("query missing binding %q: %s", part, state.query)
		}
	}
	if len(state.args) != 7 || state.args[0].Value != "approval-1" || state.args[1].Value != "user-1" || state.args[2].Value != "device-1" || state.args[3].Value != "token-1" || state.args[4].Value != "systemd.unit.restart" || state.args[6].Value != int64(9) {
		t.Fatalf("unexpected SQL args: %#v", state.args)
	}
	state.rows = 0
	if err := (SQLApprovalVerifier{DB: db}).Consume("approval-1", testApprovalBinding()); !errors.Is(err, ErrApprovalInvalid) {
		t.Fatalf("replay error = %v", err)
	}
}

func TestSQLApprovalVerifierFailsClosedOnInvalidBindingOrDatabase(t *testing.T) {
	if err := (SQLApprovalVerifier{}).Consume("approval-1", testApprovalBinding()); !errors.Is(err, ErrApprovalInvalid) {
		t.Fatalf("nil DB error = %v", err)
	}
	binding := testApprovalBinding()
	binding.ArgumentsSHA256 = "not-a-digest"
	state := &approvalDriverState{rows: 1}
	db := sql.OpenDB(approvalConnector{state})
	defer db.Close()
	if err := (SQLApprovalVerifier{DB: db}).Consume("approval-1", binding); !errors.Is(err, ErrApprovalInvalid) {
		t.Fatalf("invalid digest error = %v", err)
	}
	state.err = errors.New("database unavailable")
	if err := (SQLApprovalVerifier{DB: db}).Consume("approval-1", testApprovalBinding()); !errors.Is(err, ErrApprovalInvalid) {
		t.Fatalf("database error = %v", err)
	}
}
