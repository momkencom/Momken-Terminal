package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestValidateSecretInputRequiresSafeNameAndSupportedScope(t *testing.T) {
	valid := secretInput{Name: "DATABASE_URL", Value: "postgres://example", Type: "connection_string", Scope: "environment", Environment: "development"}
	if err := validateSecretInput(valid); err != nil {
		t.Fatalf("valid secret rejected: %v", err)
	}
	cases := []struct {
		name string
		edit func(*secretInput)
	}{
		{"empty name", func(v *secretInput) { v.Name = "  " }},
		{"invalid name", func(v *secretInput) { v.Name = "DATABASE_URL; rm -rf /" }},
		{"empty value", func(v *secretInput) { v.Value = "" }},
		{"unsupported type", func(v *secretInput) { v.Type = "unknown" }},
		{"unsupported scope", func(v *secretInput) { v.Scope = "everyone" }},
		{"unsupported project scope", func(v *secretInput) { v.Scope = "project" }},
		{"unsupported job scope", func(v *secretInput) { v.Scope = "job" }},
		{"device scope without reference", func(v *secretInput) { v.Scope = "device"; v.ScopeRef = "" }},
		{"unsupported environment", func(v *secretInput) { v.Environment = "production;drop" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := valid
			tc.edit(&input)
			if err := validateSecretInput(input); err == nil {
				t.Fatal("invalid secret input was accepted")
			}
		})
	}
}

func TestSecretResponseNeverContainsCiphertextOrValue(t *testing.T) {
	response := secretResponse{ID: "secret-1", Name: "DATABASE_URL", Type: "connection_string", Scope: "environment", Environment: "development", Version: 1}
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"ciphertext"`) || strings.Contains(string(encoded), `"value"`) {
		t.Fatalf("secret response exposed secret material: %s", encoded)
	}
}

func TestSecretsVaultPostgresLifecycleAndOwnerIsolation(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	migration, err := os.ReadFile("../../migrations/027_secrets_vault.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(string(migration)); err != nil {
		t.Fatalf("apply secrets migration: %v", err)
	}
	f.handler.encryptionKey = []byte("0123456789abcdef0123456789abcdef")
	secretValue := "postgres://private-user:private-password@db.example.test/app"
	input := secretInput{Name: "DATABASE_URL", Value: secretValue, Description: "Primary database", Type: "connection_string", Scope: "environment", Environment: "development"}
	body, _ := json.Marshal(input)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/secrets", bytes.NewReader(body)).WithContext(context.WithValue(context.Background(), webSessionUserIDContextKey{}, f.userID))
	response := httptest.NewRecorder()
	f.handler.createSecret(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), secretValue) || strings.Contains(response.Body.String(), "ciphertext") {
		t.Fatal("create response exposed secret material")
	}
	var id, ciphertext string
	var version int
	if err := f.db.QueryRow(`SELECT id::text,ciphertext,version FROM secrets WHERE user_id=$1 AND name='DATABASE_URL'`, f.userID).Scan(&id, &ciphertext, &version); err != nil {
		t.Fatal(err)
	}
	if ciphertext == secretValue || version != 1 {
		t.Fatalf("secret was not encrypted/versioned: version=%d", version)
	}
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/secrets", nil).WithContext(context.WithValue(context.Background(), webSessionUserIDContextKey{}, f.userID))
	listRes := httptest.NewRecorder()
	f.handler.listSecrets(listRes, listReq)
	if listRes.Code != http.StatusOK || strings.Contains(listRes.Body.String(), secretValue) || strings.Contains(listRes.Body.String(), ciphertext) {
		t.Fatalf("unsafe list response status=%d body=%s", listRes.Code, listRes.Body.String())
	}
	rotatedValue := "postgres://rotated:rotated-password@db.example.test/app"
	input.Value = rotatedValue
	body, _ = json.Marshal(input)
	rotateReq := httptest.NewRequest(http.MethodPut, "/api/v1/secrets/"+id, bytes.NewReader(body)).WithContext(context.WithValue(context.Background(), webSessionUserIDContextKey{}, f.userID))
	rotateReq.SetPathValue("id", id)
	rotateRes := httptest.NewRecorder()
	f.handler.rotateSecret(rotateRes, rotateReq)
	if rotateRes.Code != http.StatusOK || strings.Contains(rotateRes.Body.String(), rotatedValue) {
		t.Fatalf("rotate status=%d body=%s", rotateRes.Code, rotateRes.Body.String())
	}
	var nextCiphertext string
	if err := f.db.QueryRow(`SELECT ciphertext,version FROM secrets WHERE id=$1`, id).Scan(&nextCiphertext, &version); err != nil {
		t.Fatal(err)
	}
	if nextCiphertext == ciphertext || version != 2 {
		t.Fatalf("rotation did not replace ciphertext and increment version: version=%d", version)
	}
	var auditMetadata string
	if err := f.db.QueryRow(`SELECT metadata::text FROM audit_events WHERE user_id=$1 AND resource_id=$2 AND action='secret.rotated' ORDER BY created_at DESC LIMIT 1`, f.userID, id).Scan(&auditMetadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(auditMetadata, secretValue) || strings.Contains(auditMetadata, rotatedValue) || strings.Contains(auditMetadata, nextCiphertext) {
		t.Fatal("audit record exposed secret material")
	}
	otherEmail := "secrets-other-" + f.email
	var otherID string
	if err := f.db.QueryRow(`INSERT INTO users(email,display_name) VALUES($1,'Other user') RETURNING id::text`, otherEmail).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	otherReq := httptest.NewRequest(http.MethodDelete, "/api/v1/secrets/"+id, nil).WithContext(context.WithValue(context.Background(), webSessionUserIDContextKey{}, otherID))
	otherReq.SetPathValue("id", id)
	otherRes := httptest.NewRecorder()
	f.handler.deleteSecret(otherRes, otherReq)
	if otherRes.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete status=%d", otherRes.Code)
	}
	if _, err := f.db.Exec(`DELETE FROM users WHERE id=$1`, otherID); err != nil {
		t.Fatal(err)
	}
}
