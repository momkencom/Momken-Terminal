package httpapi

import "testing"

func TestValidateJobSecretBindings(t *testing.T) {
	validID := "123e4567-e89b-12d3-a456-426614174000"
	cases := []struct {
		name     string
		bindings map[string]string
		wantErr  bool
	}{
		{"valid reference", map[string]string{"DATABASE_URL": "vault://secrets/" + validID}, false},
		{"invalid environment name", map[string]string{"DATABASE-URL": "vault://secrets/" + validID}, true},
		{"non-vault reference", map[string]string{"DATABASE_URL": "secret://" + validID}, true},
		{"invalid secret id", map[string]string{"DATABASE_URL": "vault://secrets/not-a-uuid"}, true},
		{"too many bindings", makeBindings(65, validID), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateJobSecretBindings(tc.bindings)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateJobSecretBindings() error = %v, wantErr %t", err, tc.wantErr)
			}
		})
	}
}

func makeBindings(count int, id string) map[string]string {
	out := make(map[string]string, count)
	for i := 0; i < count; i++ {
		out[string(rune('A'+i))+"_VALUE"] = "vault://secrets/" + id
	}
	return out
}

func TestRedactSecretValues(t *testing.T) {
	got := redactSecretValues("connected with token=top-secret", map[string]string{"TOKEN": "top-secret"})
	if got != "connected with token=[REDACTED]" {
		t.Fatalf("redactSecretValues() = %q", got)
	}
}

func TestJobSecretScopeAllowed(t *testing.T) {
	cases := []struct {
		name              string
		scope             string
		scopeRef          string
		hostID            string
		environment       string
		secretEnvironment string
		want              bool
	}{
		{"global without reference", "global", "", "host-a", "production", "", true},
		{"global rejects reference", "global", "host-a", "host-a", "production", "", false},
		{"device exact host", "device", "host-a", "host-a", "production", "", true},
		{"device rejects other host", "device", "host-a", "host-b", "production", "", false},
		{"device rejects empty host", "device", "host-a", "", "production", "", false},
		{"environment exact match", "environment", "", "host-a", "production", "production", true},
		{"environment mismatch", "environment", "", "host-a", "staging", "production", false},
		{"environment requires job environment", "environment", "", "host-a", "", "production", false},
		{"environment rejects scoped reference", "environment", "project-a", "host-a", "production", "production", false},
		{"global rejects mismatched secret environment", "global", "", "host-a", "staging", "production", false},
		{"project scope rejected", "project", "project-a", "host-a", "production", "", false},
		{"job scope rejected", "job", "job-a", "host-a", "production", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jobSecretScopeAllowed(tc.scope, tc.scopeRef, tc.hostID, tc.environment, tc.secretEnvironment)
			if got != tc.want {
				t.Fatalf("jobSecretScopeAllowed() = %t, want %t", got, tc.want)
			}
		})
	}
}
