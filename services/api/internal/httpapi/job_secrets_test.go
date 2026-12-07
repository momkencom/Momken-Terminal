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
