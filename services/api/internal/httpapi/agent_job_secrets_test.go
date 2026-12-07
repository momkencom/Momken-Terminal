package httpapi

import (
    "encoding/json"
    "strings"
    "testing"
)
func TestAgentJobPayloadEncryptsSecretsAtRestAndDecryptsForAuthenticatedDispatch(t *testing.T) {
    key := []byte("0123456789abcdef0123456789abcdef")
    secret := "do-not-store-this-plaintext"
    encoded, err := encryptAgentJobPayload(key, "./run-task", map[string]string{"API_TOKEN": secret})
    if err != nil { t.Fatal(err) }
    if strings.Contains(string(encoded), secret) { t.Fatal("plaintext secret was persisted in Agent payload") }
    var raw map[string]any
    if err := json.Unmarshal(encoded, &raw); err != nil { t.Fatal(err) }
    if _, ok := raw["encrypted_environment"]; !ok { t.Fatal("encrypted environment missing") }
    decoded, err := decryptAgentJobPayload(key, encoded)
    if err != nil { t.Fatal(err) }
    if decoded.Command != "./run-task" || decoded.Environment["API_TOKEN"] != secret { t.Fatalf("unexpected decoded payload: %#v", decoded) }
}
func TestAgentJobPayloadRejectsWrongEncryptionKey(t *testing.T) {
    encoded, err := encryptAgentJobPayload([]byte("0123456789abcdef0123456789abcdef"), "true", map[string]string{"TOKEN":"secret"})
    if err != nil { t.Fatal(err) }
    if _, err := decryptAgentJobPayload([]byte("abcdef0123456789abcdef0123456789"), encoded); err == nil { t.Fatal("expected decryption failure") }
}
func TestRedactAgentJobResultRemovesSecretFromOutputAndError(t *testing.T) {
    output, taskErr := redactAgentJobResult("token=secret-value", "failed: secret-value", map[string]string{"TOKEN":"secret-value"})
    if strings.Contains(output, "secret-value") || strings.Contains(taskErr, "secret-value") { t.Fatal("secret leaked into persisted result") }
}
