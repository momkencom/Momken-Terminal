package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

var secretNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,127}$`)
var supportedSecretTypes = map[string]bool{"api_key": true, "password": true, "ssh_key": true, "connection_string": true, "certificate": true, "encryption_key": true, "json": true, "token": true, "env": true}
var supportedSecretScopes = map[string]bool{"global": true, "environment": true, "device": true}
var supportedSecretEnvironments = map[string]bool{"": true, "development": true, "staging": true, "production": true}

type secretInput struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Scope       string `json:"scope"`
	ScopeRef    string `json:"scope_ref"`
	Environment string `json:"environment"`
}

type secretResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Type        string    `json:"type"`
	Scope       string    `json:"scope"`
	ScopeRef    string    `json:"scope_ref"`
	Environment string    `json:"environment"`
	Version     int       `json:"version"`
	HasValue    bool      `json:"has_value"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func validateSecretInput(input secretInput) error {
	if !secretNamePattern.MatchString(strings.TrimSpace(input.Name)) || input.Name != strings.TrimSpace(input.Name) {
		return errors.New("secret name must be a valid environment-style identifier")
	}
	if strings.TrimSpace(input.Value) == "" || len(input.Value) > 64*1024 {
		return errors.New("secret value is required and must not exceed 64 KiB")
	}
	if !supportedSecretTypes[input.Type] {
		return errors.New("unsupported secret type")
	}
	if !supportedSecretScopes[input.Scope] {
		return errors.New("unsupported secret scope")
	}
	if !supportedSecretEnvironments[input.Environment] {
		return errors.New("unsupported environment")
	}
	if input.Scope == "environment" && input.Environment == "" {
		return errors.New("environment is required for environment-scoped secrets")
	}
	if input.Scope == "device" && strings.TrimSpace(input.ScopeRef) == "" {
		return errors.New("scope_ref is required for device-scoped secrets")
	}
	if len(input.Description) > 500 || len(input.ScopeRef) > 200 {
		return errors.New("secret metadata is too long")
	}
	return nil
}

func (h *Handler) secretsUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.db == nil || len(h.encryptionKey) != 32 {
		writeError(w, http.StatusServiceUnavailable, "secrets vault is not configured")
		return "", false
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return "", false
	}
	return userID, true
}

func (h *Handler) listSecrets(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.secretsUser(w, r)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text,name,description,secret_type,scope,scope_ref,environment,version,true,created_at,updated_at FROM secrets WHERE user_id=$1 ORDER BY updated_at DESC LIMIT 500`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load secrets")
		return
	}
	defer rows.Close()
	items := make([]secretResponse, 0)
	for rows.Next() {
		var item secretResponse
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Type, &item.Scope, &item.ScopeRef, &item.Environment, &item.Version, &item.HasValue, &item.CreatedAt, &item.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not load secrets")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load secrets")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func decodeSecretInput(w http.ResponseWriter, r *http.Request) (secretInput, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 70<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input secretInput
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid secret payload")
		return secretInput{}, false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return secretInput{}, false
	}
	if err := validateSecretInput(input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return secretInput{}, false
	}
	return input, true
}

func recordSecretAudit(r *http.Request, tx *sql.Tx, userID, action, secretID string, metadata map[string]any) error {
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user',$2,'secret',$3,$4::jsonb)`, userID, action, secretID, string(encoded))
	return err
}

func (h *Handler) createSecret(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.secretsUser(w, r)
	if !ok {
		return
	}
	input, ok := decodeSecretInput(w, r)
	if !ok {
		return
	}
	ciphertext, err := secretbox.Encrypt(h.encryptionKey, input.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not encrypt secret")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save secret")
		return
	}
	defer tx.Rollback()
	var item secretResponse
	err = tx.QueryRowContext(r.Context(), `INSERT INTO secrets(user_id,name,description,secret_type,scope,scope_ref,environment,ciphertext) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text,name,description,secret_type,scope,scope_ref,environment,version,true,created_at,updated_at`, userID, input.Name, input.Description, input.Type, input.Scope, input.ScopeRef, input.Environment, ciphertext).Scan(&item.ID, &item.Name, &item.Description, &item.Type, &item.Scope, &item.ScopeRef, &item.Environment, &item.Version, &item.HasValue, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "a secret with this name already exists in this scope")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not save secret")
		return
	}
	if err = recordSecretAudit(r, tx, userID, "secret.created", item.ID, map[string]any{"version": item.Version, "scope": item.Scope, "environment": item.Environment}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record secret audit")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit secret")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) rotateSecret(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.secretsUser(w, r)
	if !ok {
		return
	}
	input, ok := decodeSecretInput(w, r)
	if !ok {
		return
	}
	ciphertext, err := secretbox.Encrypt(h.encryptionKey, input.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not encrypt secret")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not rotate secret")
		return
	}
	defer tx.Rollback()
	var item secretResponse
	err = tx.QueryRowContext(r.Context(), `UPDATE secrets SET name=$1,description=$2,secret_type=$3,scope=$4,scope_ref=$5,environment=$6,ciphertext=$7,version=version+1,updated_at=now() WHERE id=$8 AND user_id=$9 RETURNING id::text,name,description,secret_type,scope,scope_ref,environment,version,true,created_at,updated_at`, input.Name, input.Description, input.Type, input.Scope, input.ScopeRef, input.Environment, ciphertext, r.PathValue("id"), userID).Scan(&item.ID, &item.Name, &item.Description, &item.Type, &item.Scope, &item.ScopeRef, &item.Environment, &item.Version, &item.HasValue, &item.CreatedAt, &item.UpdatedAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "secret not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not rotate secret")
		return
	}
	if err = recordSecretAudit(r, tx, userID, "secret.rotated", item.ID, map[string]any{"version": item.Version, "scope": item.Scope, "environment": item.Environment}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record secret audit")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit secret rotation")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteSecret(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.secretsUser(w, r)
	if !ok {
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete secret")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `DELETE FROM secrets WHERE id=$1 AND user_id=$2`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete secret")
		return
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		writeError(w, http.StatusNotFound, "secret not found")
		return
	}
	if err = recordSecretAudit(r, tx, userID, "secret.deleted", r.PathValue("id"), map[string]any{}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record secret audit")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit secret deletion")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
