package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

var jobEnvironmentNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
var vaultSecretReferencePattern = regexp.MustCompile(`^vault://secrets/([0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12})$`)

func validateJobSecretBindings(bindings map[string]string) error {
	if len(bindings) > 64 {
		return errors.New("at most 64 secret bindings are allowed")
	}
	for name, reference := range bindings {
		if !jobEnvironmentNamePattern.MatchString(name) {
			return errors.New("secret binding names must be valid environment variable identifiers")
		}
		if !vaultSecretReferencePattern.MatchString(reference) {
			return errors.New("secret bindings must use vault://secrets/{uuid} references")
		}
	}
	return nil
}

// resolveJobSecretBindings decrypts only secrets owned by the caller and explicitly
// scoped for this device/environment. Plaintext is returned only to the in-process runner.
func (h *Handler) resolveJobSecretBindings(ctx context.Context, userID, hostID, environment string, bindings map[string]string) (map[string]string, []string, error) {
	if err := validateJobSecretBindings(bindings); err != nil {
		return nil, nil, err
	}
	if len(bindings) == 0 {
		return map[string]string{}, nil, nil
	}
	if len(h.encryptionKey) != 32 || h.db == nil {
		return nil, nil, errors.New("secrets vault is not configured")
	}
	values := make(map[string]string, len(bindings))
	ids := make([]string, 0, len(bindings))
	for variable, reference := range bindings {
		match := vaultSecretReferencePattern.FindStringSubmatch(reference)
		if len(match) != 2 {
			return nil, nil, errors.New("invalid secret reference")
		}
		var ciphertext, scope, scopeRef, secretEnvironment string
		var expiresAt sql.NullTime
		err := h.db.QueryRowContext(ctx, `SELECT ciphertext,scope,scope_ref,environment,expires_at FROM secrets WHERE id=$1 AND user_id=$2`, match[1], userID).Scan(&ciphertext, &scope, &scopeRef, &secretEnvironment, &expiresAt)
		if err != nil {
			return nil, nil, errors.New("secret is unavailable or not owned by this user")
		}
		allowed := jobSecretScopeAllowed(scope, scopeRef, hostID, environment, secretEnvironment)
		if !allowed || (secretEnvironment != "" && secretEnvironment != environment) || (expiresAt.Valid && !expiresAt.Time.After(nowUTC())) {
			return nil, nil, errors.New("secret is not authorized for this device and environment")
		}
		value, err := secretbox.Decrypt(h.encryptionKey, ciphertext)
		if err != nil {
			return nil, nil, errors.New("secret could not be decrypted")
		}
		values[variable] = value
		ids = append(ids, match[1])
	}
	return values, ids, nil
}


func jobSecretScopeAllowed(scope, scopeRef, hostID, environment, secretEnvironment string) bool {
	if secretEnvironment != "" && secretEnvironment != environment {
		return false
	}
	switch scope {
	case "global":
		return scopeRef == ""
	case "device":
		return hostID != "" && scopeRef == hostID
	case "environment":
		return scopeRef == "" && environment != "" && secretEnvironment == environment
	default:
		return false
	}
}

func nowUTC() time.Time { return time.Now().UTC() }

func normalizeJobEnvironment(value string) string { return strings.TrimSpace(strings.ToLower(value)) }

// redactSecretValues prevents commands that print their environment from persisting
// secret plaintext in job output or error text.
func redactSecretValues(value string, secrets map[string]string) string {
	for _, secret := range secrets {
		if secret != "" {
			value = strings.ReplaceAll(value, secret, "[REDACTED]")
		}
	}
	return value
}
