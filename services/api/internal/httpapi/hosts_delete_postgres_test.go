package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeleteHostRemovesOwnedDevice(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/hosts/"+f.hostID, nil)
	req.SetPathValue("id", f.hostID)
	response := httptest.NewRecorder()

	f.handler.deleteHost(response, req)
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", response.Code, response.Body.String())
	}
	var exists bool
	if err := f.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, f.hostID, f.userID).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("owned host still exists after deletion")
	}
}

func TestDeleteHostDoesNotDeleteAnotherUsersDevice(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	var otherUserID, otherHostID string
	if err := f.db.QueryRow(`INSERT INTO users(email,display_name) VALUES('delete-owner-check@integration.test','Other owner') RETURNING id::text`).Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	defer f.db.Exec(`DELETE FROM users WHERE id=$1`, otherUserID)
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type) VALUES($1,'other-host','127.0.0.1',22,'tester','password') RETURNING id::text`, otherUserID).Scan(&otherHostID); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/hosts/"+otherHostID, nil)
	req.SetPathValue("id", otherHostID)
	response := httptest.NewRecorder()
	f.handler.deleteHost(response, req)
	if response.Code != http.StatusNotFound {
		t.Fatalf("cross-owner delete status = %d, want 404", response.Code)
	}
	var exists bool
	if err := f.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, otherHostID, otherUserID).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("device owned by another user was deleted")
	}
}

func TestDeleteHostRequiresActiveSessionsToBeClosed(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	if _, err := f.db.Exec(`INSERT INTO terminal_sessions(user_id,host_id,state,cols,rows) VALUES($1,$2,'active',120,36)`, f.userID, f.hostID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/hosts/"+f.hostID, nil)
	req.SetPathValue("id", f.hostID)
	response := httptest.NewRecorder()
	f.handler.deleteHost(response, req)
	if response.Code != http.StatusConflict {
		t.Fatalf("delete with active session status = %d, want 409: %s", response.Code, response.Body.String())
	}
	var exists bool
	if err := f.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1)`, f.hostID).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("device was deleted while its terminal session was active")
	}
}
