package httpapi

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

type privilegedApprovalCreateInput struct {
	ActorID   string          `json:"actor_id"`
	Operation string          `json:"operation"`
	Arguments json.RawMessage `json:"arguments"`
}

type privilegedApprovalCreateResponse struct {
	ID            string    `json:"id"`
	DeviceID      string    `json:"device_id"`
	ActorID       string    `json:"actor_id"`
	Operation     string    `json:"operation"`
	ArgumentsHash string    `json:"arguments_sha256"`
	PolicyVersion int64     `json:"policy_version"`
	Status        string    `json:"status"`
	ExpiresAt     time.Time `json:"expires_at"`
}

func (h *Handler) createPrivilegedApproval(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.ownedPrivilegedPolicyHost(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, privileged.MaxArgumentBytes+(4<<10))
	var input privilegedApprovalCreateInput
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid privileged approval request")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	input.ActorID = strings.TrimSpace(input.ActorID)
	if input.ActorID == "" || len(input.ActorID) > 128 {
		writeError(w, http.StatusBadRequest, "actor_id must identify an MCP token")
		return
	}
	_, exists := privilegedMutatingOperations[input.Operation]
	if !exists {
		writeError(w, http.StatusBadRequest, "operation is not an approval-required privileged operation")
		return
	}
	if err := privileged.ValidateArguments(input.Operation, input.Arguments); err != nil {
		writeError(w, http.StatusBadRequest, "invalid operation arguments")
		return
	}
	digestHex, err := privileged.ArgumentsDigest(input.Arguments)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid operation arguments")
		return
	}
	digest, err := hex.DecodeString(digestHex)
	if err != nil || len(digest) != 32 {
		writeError(w, http.StatusBadRequest, "invalid operation arguments")
		return
	}
	var policyVersion int64
	var enabled bool
	var allowed []string
	var allowedJSON string
	if err := h.db.QueryRowContext(r.Context(), `SELECT enabled,array_to_json(allowed_operations)::text,policy_version FROM privileged_device_policies WHERE host_id=$1 AND user_id=$2`, r.PathValue("id"), userID).Scan(&enabled, &allowedJSON, &policyVersion); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusForbidden, "privileged channel is not enabled for this device")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load privileged policy")
		return
	}
	if err := json.Unmarshal([]byte(allowedJSON), &allowed); err != nil {
		writeError(w, http.StatusInternalServerError, "could not decode privileged policy")
		return
	}
	if !enabled || !containsString(allowed, input.Operation) {
		writeError(w, http.StatusForbidden, "operation is not enabled by the device owner policy")
		return
	}
	var actorAllowed bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM mcp_tokens t WHERE t.id=$1 AND t.user_id=$2 AND t.revoked_at IS NULL AND 'exec'=ANY(t.scopes) AND (NOT t.host_restrictions_enabled OR EXISTS(SELECT 1 FROM mcp_token_hosts th WHERE th.token_id=t.id AND th.host_id=$3)))`, input.ActorID, userID, r.PathValue("id")).Scan(&actorAllowed); err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify approval actor")
		return
	}
	if !actorAllowed {
		writeError(w, http.StatusBadRequest, "actor token is not active or is not authorized for this device")
		return
	}
	var summary map[string]any
	if err := json.Unmarshal(input.Arguments, &summary); err != nil {
		writeError(w, http.StatusBadRequest, "invalid operation arguments")
		return
	}
	encodedSummary, _ := json.Marshal(summary)
	var response privilegedApprovalCreateResponse
	response.DeviceID = r.PathValue("id")
	response.ActorID = input.ActorID
	response.Operation = input.Operation
	response.ArgumentsHash = digestHex
	response.PolicyVersion = policyVersion
	response.Status = "pending"
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create privileged approval request")
		return
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(r.Context(), `INSERT INTO mcp_approvals(user_id,token_id,host_id,tool,payload_sha256,payload_summary,expires_at,privileged_operation,privileged_arguments_sha256,privileged_policy_version) VALUES($1,$2,$3,$4,$5,$6,now()+interval '2 minutes',$4,$5,$7) RETURNING id::text,expires_at`, userID, input.ActorID, r.PathValue("id"), input.Operation, digest, encodedSummary, policyVersion).Scan(&response.ID, &response.ExpiresAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create privileged approval request")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"approval_id": response.ID, "actor_id": input.ActorID, "operation": input.Operation, "arguments_sha256": digestHex, "policy_version": policyVersion, "status": "pending"})
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','privileged.approval.requested','host',$2,$3::jsonb)`, userID, r.PathValue("id"), string(metadata)); err != nil {
		writeError(w, http.StatusInternalServerError, "could not audit privileged approval request")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit privileged approval request")
		return
	}
	writeJSON(w, http.StatusCreated, response)
}
