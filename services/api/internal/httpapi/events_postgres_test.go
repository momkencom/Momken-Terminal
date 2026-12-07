package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDashboardEventsRequiresSessionAndStreamsInitialSnapshot(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	h := f.handler
	route := h.webSessionGuard(http.HandlerFunc(h.dashboardEvents))

	unauthenticated := httptest.NewRecorder()
	route.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated dashboard events status = %d, want 401", unauthenticated.Code)
	}

	loginRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	loginResponse := httptest.NewRecorder()
	if err := h.setSession(loginResponse, loginRequest, f.userID); err != nil {
		t.Fatalf("create authenticated test session: %v", err)
	}
	cookies := loginResponse.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "momken_session" {
		t.Fatalf("session cookie = %#v, want momken_session", cookies)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil).WithContext(ctx)
	req.AddCookie(cookies[0])
	response := httptest.NewRecorder()
	route.ServeHTTP(response, req)

	if response.Code != http.StatusOK {
		t.Fatalf("authenticated dashboard events status = %d, body = %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	if !strings.Contains(response.Body.String(), "event: dashboard.update\n") {
		t.Fatalf("initial dashboard.update event missing: %q", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "\"jobs\":[]") || !strings.Contains(response.Body.String(), "\"alerts\":[]") {
		t.Fatalf("initial dashboard snapshot is incomplete: %q", response.Body.String())
	}
}
