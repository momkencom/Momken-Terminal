package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDockerContainerActionRejectsInvalidPayloadBeforeConnecting(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	for _, body := range []string{
		`{"resource":"api; touch /tmp/pwned","action":"restart"}`,
		`{"resource":"api","action":"delete"}`,
		`{"resource":"api","action":"restart","extra":true}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hosts/"+f.hostID+"/docker/action", bytes.NewBufferString(body))
		req.SetPathValue("id", f.hostID)
		response := httptest.NewRecorder()
		f.handler.dockerContainerAction(response, req)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("payload %s returned %d, want 400: %s", body, response.Code, response.Body.String())
		}
	}
}

func TestDockerContainerLogsRejectsUnsafeResourceAndTail(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	cases := []struct{ target, resource string }{
		{"/api/v1/hosts/" + f.hostID + "/docker/api/logs?tail=20", "../etc"},
		{"/api/v1/hosts/" + f.hostID + "/docker/api/logs?tail=301", "api"},
	}
	for _, item := range cases {
		req := httptest.NewRequest(http.MethodGet, item.target, nil)
		req.SetPathValue("id", f.hostID)
		req.SetPathValue("resource", item.resource)
		response := httptest.NewRecorder()
		f.handler.dockerContainerLogs(response, req)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("target %s returned %d, want 400: %s", item.target, response.Code, response.Body.String())
		}
	}
}
