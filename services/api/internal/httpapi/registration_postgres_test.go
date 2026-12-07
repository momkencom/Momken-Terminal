package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newRegistrationRouter(t *testing.T, f *postgresApprovalFixture) http.Handler {
	t.Helper()
	t.Setenv("LOCAL_ADMIN_PASSWORD", "")
	t.Setenv("MONITORING_COLLECTION_ENABLED", "false")
	return NewWithDB(f.db, nil, f.email)
}

func registerAccount(t *testing.T, handler http.Handler, email, password, inviteCode string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"email": email, "password": password, "display_name": "New individual", "invite_code": inviteCode,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestOpenRegistrationCreatesAnIndividualAccountAndSession(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	t.Setenv("REGISTRATION_MODE", "")
	email := fmt.Sprintf("open-registration-%d@integration.test", time.Now().UnixNano())
	handler := newRegistrationRouter(t, f)
	response := registerAccount(t, handler, email, "long-enough-password-123", "")
	if response.Code != http.StatusCreated {
		t.Fatalf("open registration status=%d body=%s", response.Code, response.Body.String())
	}
	t.Cleanup(func() { _, _ = f.db.Exec("DELETE FROM users WHERE lower(email)=lower($1)", email) })
	var sessionCookie *http.Cookie
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "momken_session" {
			sessionCookie = cookie
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatal("successful registration did not create an authenticated session")
	}
	var userID string
	var passwordHash []byte
	if err := f.db.QueryRow("SELECT id::text,password_hash FROM users WHERE lower(email)=lower($1)", email).Scan(&userID, &passwordHash); err != nil {
		t.Fatal(err)
	}
	if userID == "" || len(passwordHash) == 0 {
		t.Fatal("registered account is missing its identity or password hash")
	}
	me := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	me.AddCookie(sessionCookie)
	meResponse := httptest.NewRecorder()
	handler.ServeHTTP(meResponse, me)
	if meResponse.Code != http.StatusOK {
		t.Fatalf("new account session was not authenticated: status=%d body=%s", meResponse.Code, meResponse.Body.String())
	}
}

func TestInviteOnlyRegistrationRequiresConfiguredInviteCode(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	t.Setenv("REGISTRATION_MODE", "invite_only")
	t.Setenv("REGISTRATION_INVITE_CODE", "invite-secret-for-test")
	handler := newRegistrationRouter(t, f)

	missing := registerAccount(t, handler, "missing-invite@integration.test", "long-enough-password-123", "")
	if missing.Code != http.StatusForbidden {
		t.Fatalf("missing invite code status=%d body=%s", missing.Code, missing.Body.String())
	}
	wrong := registerAccount(t, handler, "wrong-invite@integration.test", "long-enough-password-123", "wrong")
	if wrong.Code != http.StatusForbidden {
		t.Fatalf("wrong invite code status=%d body=%s", wrong.Code, wrong.Body.String())
	}
	validEmail := fmt.Sprintf("invited-%d@integration.test", time.Now().UnixNano())
	valid := registerAccount(t, handler, validEmail, "long-enough-password-123", "invite-secret-for-test")
	if valid.Code != http.StatusCreated {
		t.Fatalf("valid invite registration status=%d body=%s", valid.Code, valid.Body.String())
	}
	t.Cleanup(func() { _, _ = f.db.Exec("DELETE FROM users WHERE lower(email)=lower($1)", validEmail) })
}

func TestClosedRegistrationRejectsNewAccounts(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	t.Setenv("REGISTRATION_MODE", "closed")
	email := fmt.Sprintf("closed-registration-%d@integration.test", time.Now().UnixNano())
	response := registerAccount(t, newRegistrationRouter(t, f), email, "long-enough-password-123", "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("closed registration status=%d body=%s", response.Code, response.Body.String())
	}
	var exists bool
	if err := f.db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE lower(email)=lower($1))", email).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("closed registration created an account")
	}
}

func TestSMTPTestEndpointFailsClosedWhenSMTPIsNotConfigured(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_FROM", "")
	handler := newRegistrationRouter(t, f)
	recorder := httptest.NewRecorder()
	if err := f.handler.setSession(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/settings/email/test", nil), f.userID); err != nil {
		t.Fatal(err)
	}
	var sessionCookie *http.Cookie
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "momken_session" {
			sessionCookie = cookie
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/email/test", nil)
	req.AddCookie(sessionCookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured SMTP test status=%d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "SMTP_PASSWORD") || strings.Contains(response.Body.String(), "smtp_password") {
		t.Fatalf("SMTP endpoint exposed configuration secrets: %s", response.Body.String())
	}
}

func TestRegistrationInfoReportsModeWithoutExposingInviteSecret(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	for _, test := range []struct {
		mode string
		code string
		want string
	}{
		{"", "", "\"mode\":\"open\""},
		{"invite_only", "", "\"enabled\":false"},
		{"invite_only", "private-invite", "\"invite_required\":true"},
		{"closed", "", "\"enabled\":false"},
		{"unexpected", "", "\"mode\":\"closed\""},
	} {
		t.Run(test.mode+"/"+test.code, func(t *testing.T) {
			t.Setenv("REGISTRATION_MODE", test.mode)
			t.Setenv("REGISTRATION_INVITE_CODE", test.code)
			response := httptest.NewRecorder()
			f.handler.registrationInfo(response, httptest.NewRequest(http.MethodGet, "/api/v1/auth/registration", nil))
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), test.want) {
				t.Fatalf("registration info status=%d body=%s want fragment=%s", response.Code, response.Body.String(), test.want)
			}
			if strings.Contains(response.Body.String(), test.code) && test.code != "" {
				t.Fatal("registration status leaked the configured invite secret")
			}
		})
	}
}

func TestEmailSettingsNeverReturnsSMTPCredentials(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	t.Setenv("SMTP_HOST", "mail.example.test")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_USERNAME", "private-mail-user")
	t.Setenv("SMTP_PASSWORD", "private-mail-password")
	t.Setenv("SMTP_FROM", "noreply@example.test")
	response := httptest.NewRecorder()
	f.handler.emailSettings(response, httptest.NewRequest(http.MethodGet, "/api/v1/settings/email", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("email settings status=%d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "private-mail-user") || strings.Contains(response.Body.String(), "private-mail-password") {
		t.Fatalf("email settings exposed SMTP credentials: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "\"configured\":true") {
		t.Fatalf("email settings did not report configured SMTP: %s", response.Body.String())
	}
}

func TestRegistrationRejectsWeakPasswordsAndDuplicateEmails(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	t.Setenv("REGISTRATION_MODE", "open")
	handler := newRegistrationRouter(t, f)
	weakEmail := fmt.Sprintf("weak-password-%d@integration.test", time.Now().UnixNano())
	weak := registerAccount(t, handler, weakEmail, "short", "")
	if weak.Code != http.StatusBadRequest {
		t.Fatalf("weak password status=%d body=%s", weak.Code, weak.Body.String())
	}
	var weakExists bool
	if err := f.db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE lower(email)=lower($1))", weakEmail).Scan(&weakExists); err != nil {
		t.Fatal(err)
	}
	if weakExists {
		t.Fatal("invalid registration created a user row")
	}
	duplicate := registerAccount(t, handler, f.email, "long-enough-password-123", "")
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate email status=%d body=%s", duplicate.Code, duplicate.Body.String())
	}
}
