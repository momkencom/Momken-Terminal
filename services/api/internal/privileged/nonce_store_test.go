package privileged

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"
)

type nonceConnector struct{ state *nonceDriverState }
type nonceDriverState struct {
	rows  int64
	err   error
	query string
	args  []driver.NamedValue
}
type nonceConn struct{ state *nonceDriverState }

func (c nonceConnector) Connect(context.Context) (driver.Conn, error) { return nonceConn{c.state}, nil }
func (c nonceConnector) Driver() driver.Driver                        { return nonceDriver{} }

type nonceDriver struct{}

func (nonceDriver) Open(string) (driver.Conn, error)    { return nil, errors.New("connector required") }
func (c nonceConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not supported") }
func (c nonceConn) Close() error                        { return nil }
func (c nonceConn) Begin() (driver.Tx, error)           { return nil, errors.New("not supported") }
func (c nonceConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.state.query = query
	c.state.args = args
	if c.state.err != nil {
		return nil, c.state.err
	}
	return driver.RowsAffected(c.state.rows), nil
}

func TestSQLNonceStoreUsesAtomicDeviceScopedInsert(t *testing.T) {
	state := &nonceDriverState{rows: 1}
	db := sql.OpenDB(nonceConnector{state})
	defer db.Close()
	store := SQLNonceStore{DB: db}
	expires := time.Now().Add(time.Minute)
	if err := store.Consume(context.Background(), "00000000-0000-4000-8000-000000000001", "nonce-unique-123456", expires); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(state.query, "ON CONFLICT(device_id, nonce) DO NOTHING") {
		t.Fatalf("insert is not conflict-safe: %s", state.query)
	}
	if len(state.args) != 3 || state.args[1].Value != "nonce-unique-123456" {
		t.Fatalf("unexpected SQL args: %+v", state.args)
	}
	state.rows = 0
	if err := store.Consume(context.Background(), "00000000-0000-4000-8000-000000000001", "nonce-unique-123456", expires); !errors.Is(err, ErrReplay) {
		t.Fatalf("duplicate nonce error = %v", err)
	}
}

func TestSQLNonceStoreFailsClosedWhenDatabaseUnavailable(t *testing.T) {
	if err := (SQLNonceStore{}).Consume(context.Background(), "device", "nonce-unique-123456", time.Now().Add(time.Minute)); !errors.Is(err, ErrNonceStoreUnavailable) {
		t.Fatalf("nil DB error = %v", err)
	}
	state := &nonceDriverState{err: errors.New("database unavailable")}
	db := sql.OpenDB(nonceConnector{state})
	defer db.Close()
	if err := (SQLNonceStore{DB: db}).Consume(context.Background(), "device", "nonce-unique-123456", time.Now().Add(time.Minute)); !errors.Is(err, ErrNonceStoreUnavailable) {
		t.Fatalf("database error = %v", err)
	}
}
