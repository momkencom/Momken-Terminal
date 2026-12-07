package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateAgentEnrollmentTargetRequiresExistingSSHOnlyDevice(t *testing.T) {
	cases := []struct {
		name           string
		hostID         string
		connectionType string
		authType       string
		wantErr        bool
	}{
		{"missing SSH device", "", "", "", true},
		{"whitespace host ID", "   ", "ssh", "password", true},
		{"existing password SSH device", "host-1", "ssh", "password", false},
		{"existing private-key SSH device", "host-2", "ssh", "private_key", false},
		{"already hybrid device cannot be enrolled twice", "host-3", "hybrid", "password", true},
		{"Agent-only device cannot be linked as SSH", "host-4", "agent", "agent", true},
		{"SSH identity with Agent auth is invalid", "host-5", "ssh", "agent", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAgentEnrollmentTarget(tc.hostID, tc.connectionType, tc.authType)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateAgentEnrollmentTarget() error=%v wantErr=%t", err, tc.wantErr)
			}
		})
	}
}

func TestCreateAgentEnrollmentRejectsAgentOnlyFlow(t *testing.T) {
	h := &Handler{}
	req := httptest.NewRequest("POST", "/api/v1/agents/enrollments", strings.NewReader(`{"name":"standalone-agent"}`))
	recorder := httptest.NewRecorder()
	h.createAgentEnrollment(recorder, req)
	if recorder.Code != 400 {
		t.Fatalf("missing SSH host_id status=%d body=%s; want 400", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "add an SSH device first") {
		t.Fatalf("missing actionable SSH-first error: %s", recorder.Body.String())
	}
}
