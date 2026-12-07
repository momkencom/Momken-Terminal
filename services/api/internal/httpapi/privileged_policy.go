package httpapi

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
)

type privilegedPolicyInput struct {
	Enabled           bool     `json:"enabled"`
	ReadOnlyEnabled   bool     `json:"read_only_enabled"`
	AllowedOperations []string `json:"allowed_operations"`
}

type privilegedPolicyResponse struct {
	Enabled           bool     `json:"enabled"`
	ReadOnlyEnabled   bool     `json:"read_only_enabled"`
	AllowedOperations []string `json:"allowed_operations"`
	PolicyVersion     int64    `json:"policy_version"`
	ApprovalRequired  bool     `json:"approval_required"`
	DeviceKeyID       string   `json:"device_key_id,omitempty"`
	SigningKeyID      string   `json:"signing_key_id,omitempty"`
	SigningPublicKey  string   `json:"signing_public_key_base64,omitempty"`
}

var privilegedMutatingOperations = map[string]struct{}{
	"systemd.unit.restart": {},
	"agent.config.update":  {},
}

func validatePrivilegedPolicyUpdate(input privilegedPolicyInput) error {
	if len(input.AllowedOperations) > len(privilegedMutatingOperations) {
		return errors.New("too many privileged operations")
	}
	if !input.Enabled && (input.ReadOnlyEnabled || len(input.AllowedOperations) != 0) {
		return errors.New("disabled channel cannot enable capabilities")
	}
	seen := make(map[string]bool, len(input.AllowedOperations))
	for _, operation := range input.AllowedOperations {
		if operation != strings.TrimSpace(operation) {
			return errors.New("operation names must not contain surrounding whitespace")
		}
		if _, ok := privilegedMutatingOperations[operation]; !ok {
			return errors.New("operation is not in the privileged policy allowlist")
		}
		if seen[operation] {
			return errors.New("duplicate privileged operation")
		}
		seen[operation] = true
	}
	return nil
}

func (h *Handler) ownedPrivilegedPolicyHost(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return "", false
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, r.PathValue("id"), userID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify device ownership")
		return "", false
	}
	if !exists {
		writeError(w, http.StatusNotFound, "device not found")
		return "", false
	}
	return userID, true
}

func (h *Handler) getPrivilegedPolicy(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.ownedPrivilegedPolicyHost(w, r)
	if !ok {
		return
	}
	result := privilegedPolicyResponse{AllowedOperations: []string{}, PolicyVersion: 1, ApprovalRequired: true}
	var allowedJSON string
	err := h.db.QueryRowContext(r.Context(), `SELECT enabled,read_only_enabled,array_to_json(allowed_operations)::text,policy_version,device_key_id FROM privileged_device_policies WHERE host_id=$1 AND user_id=$2`, r.PathValue("id"), userID).Scan(&result.Enabled, &result.ReadOnlyEnabled, &allowedJSON, &result.PolicyVersion, &result.DeviceKeyID)
	if err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "could not load privileged policy")
		return
	}
	if err == nil {
		if decodeErr := json.Unmarshal([]byte(allowedJSON), &result.AllowedOperations); decodeErr != nil {
			writeError(w, http.StatusInternalServerError, "could not decode privileged policy")
			return
		}
	}
	if result.AllowedOperations == nil {
		result.AllowedOperations = []string{}
	}
	sort.Strings(result.AllowedOperations)
	if h.privilegedSigner != nil {
		result.SigningKeyID = h.privilegedSigner.KeyID()
		result.SigningPublicKey = base64.StdEncoding.EncodeToString(h.privilegedSigner.PublicKey())
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) putPrivilegedPolicy(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.ownedPrivilegedPolicyHost(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var input privilegedPolicyInput
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid privileged policy")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	if err := validatePrivilegedPolicyUpdate(input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.AllowedOperations == nil {
		input.AllowedOperations = []string{}
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update privileged policy")
		return
	}
	defer tx.Rollback()
	var version int64
	var deviceKeyID string
	err = tx.QueryRowContext(r.Context(), `INSERT INTO privileged_device_policies(user_id,host_id,enabled,read_only_enabled,allowed_operations,policy_version,updated_at) VALUES($1,$2,$3,$4,$5,2,now()) ON CONFLICT(host_id) DO UPDATE SET enabled=EXCLUDED.enabled,read_only_enabled=EXCLUDED.read_only_enabled,allowed_operations=EXCLUDED.allowed_operations,policy_version=privileged_device_policies.policy_version+1,updated_at=now() WHERE privileged_device_policies.user_id=EXCLUDED.user_id RETURNING policy_version,device_key_id`, userID, r.PathValue("id"), input.Enabled, input.ReadOnlyEnabled, input.AllowedOperations).Scan(&version, &deviceKeyID)
	if err != nil {
		writeError(w, http.StatusConflict, "could not update privileged policy for this device")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"enabled": input.Enabled, "read_only_enabled": input.ReadOnlyEnabled, "allowed_operations": input.AllowedOperations, "policy_version": version, "approval_required": true})
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'privileged.policy.updated','host',$2,$3::jsonb)`, userID, r.PathValue("id"), string(metadata)); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record privileged policy audit")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit privileged policy")
		return
	}
	response := privilegedPolicyResponse{Enabled: input.Enabled, ReadOnlyEnabled: input.ReadOnlyEnabled, AllowedOperations: input.AllowedOperations, PolicyVersion: version, ApprovalRequired: true, DeviceKeyID: deviceKeyID}
	if h.privilegedSigner != nil {
		response.SigningKeyID = h.privilegedSigner.KeyID()
		response.SigningPublicKey = base64.StdEncoding.EncodeToString(h.privilegedSigner.PublicKey())
	}
	writeJSON(w, http.StatusOK, response)
}
