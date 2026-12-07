package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateHostNameChangesOnlyDisplayName(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	body := []byte(`{"name":"Production VPS"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/hosts/"+f.hostID+"/name", bytes.NewReader(body))
	req.SetPathValue("id", f.hostID)
	response := httptest.NewRecorder()

	f.handler.updateHostName(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", response.Code, response.Body.String())
	}
	var name, hostname, username, authType string
	var port int
	if err := f.db.QueryRow(`SELECT name,hostname,username,auth_type,port FROM hosts WHERE id=$1 AND user_id=$2`, f.hostID, f.userID).Scan(&name, &hostname, &username, &authType, &port); err != nil {
		t.Fatal(err)
	}
	if name != "Production VPS" {
		t.Fatalf("display name = %q", name)
	}
	if hostname != "127.0.0.1" || username != "tester" || authType != "password" || port != 22 {
		t.Fatalf("connection settings changed unexpectedly: hostname=%q username=%q auth=%q port=%d", hostname, username, authType, port)
	}
}

func TestUpdateHostNameRejectsBlankName(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/hosts/"+f.hostID+"/name", bytes.NewBufferString(`{"name":"   "}`))
	req.SetPathValue("id", f.hostID)
	response := httptest.NewRecorder()
	f.handler.updateHostName(response, req)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("blank name status = %d, want 400: %s", response.Code, response.Body.String())
	}
}

func TestUpdateHostNameCannotRenameAnotherUsersDevice(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	var otherUserID, otherHostID string
	if err := f.db.QueryRow(`INSERT INTO users(email,display_name) VALUES('rename-owner-check@integration.test','Other owner') RETURNING id::text`).Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	defer f.db.Exec(`DELETE FROM users WHERE id=$1`, otherUserID)
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'private-device','192.0.2.5',22,'tester','password') RETURNING id::text`, otherUserID).Scan(&otherHostID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/hosts/"+otherHostID+"/name", bytes.NewBufferString(`{"name":"Hijacked name"}`))
	req.SetPathValue("id", otherHostID)
	response := httptest.NewRecorder()
	f.handler.updateHostName(response, req)
	if response.Code != http.StatusNotFound {
		t.Fatalf("cross-owner rename status = %d, want 404", response.Code)
	}
	var name string
	if err := f.db.QueryRow(`SELECT name FROM hosts WHERE id=$1`, otherHostID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "private-device" {
		t.Fatalf("another user's device was renamed to %q", name)
	}
}
