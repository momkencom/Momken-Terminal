package httpapi

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

type privilegedEnvelopeResponse struct {
	ApprovalID string          `json:"approval_id"`
	RequestID  string          `json:"request_id"`
	KeyID      string          `json:"key_id"`
	ExpiresAt  time.Time       `json:"expires_at"`
	Envelope   json.RawMessage `json:"envelope"`
}

// issuePrivilegedEnvelope consumes the exact owner-approved request before returning
// a short-lived signature. The approval row lock serializes competing issuance calls.
func (h *Handler) issuePrivilegedEnvelope(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.ownedPrivilegedPolicyHost(w, r)
	if !ok {
		return
	}
	if h.privilegedSigner == nil {
		writeError(w, http.StatusServiceUnavailable, "privileged signing is not configured")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue privileged request")
		return
	}
	defer tx.Rollback()

	var actorID, deviceID, operation, status, deviceKeyID string
	var summary, storedDigest []byte
	var policyVersion, currentPolicyVersion int64
	var expiresAt time.Time
	var consumedAt sql.NullTime
	var enabled, actorHasExec, actorActive, actorCanUseDevice bool
	var allowed []string
	var allowedJSON string
	err = tx.QueryRowContext(r.Context(), `SELECT a.token_id::text,a.host_id::text,a.tool,a.payload_summary,a.privileged_arguments_sha256,a.privileged_policy_version,a.status,a.expires_at,a.consumed_at,p.enabled,array_to_json(p.allowed_operations)::text,p.policy_version,p.device_key_id,('exec'=ANY(t.scopes)),(t.revoked_at IS NULL),(NOT t.host_restrictions_enabled OR EXISTS(SELECT 1 FROM mcp_token_hosts th WHERE th.token_id=t.id AND th.host_id=h.id))
		FROM mcp_approvals a
		JOIN hosts h ON h.id=a.host_id AND h.user_id=a.user_id
		JOIN mcp_tokens t ON t.id=a.token_id AND t.user_id=a.user_id
		JOIN privileged_device_policies p ON p.host_id=h.id AND p.user_id=h.user_id
		WHERE a.id=$1 AND a.host_id=$2 AND a.user_id=$3 AND a.privileged_operation=a.tool
		FOR UPDATE OF a,t,p,h`, r.PathValue("approvalID"), r.PathValue("id"), userID).Scan(&actorID, &deviceID, &operation, &summary, &storedDigest, &policyVersion, &status, &expiresAt, &consumedAt, &enabled, &allowedJSON, &currentPolicyVersion, &deviceKeyID, &actorHasExec, &actorActive, &actorCanUseDevice)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "privileged approval not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load privileged approval")
		return
	}
	if err := json.Unmarshal([]byte(allowedJSON), &allowed); err != nil {
		writeError(w, http.StatusInternalServerError, "could not decode privileged policy")
		return
	}
	if status != "approved" || consumedAt.Valid || !expiresAt.After(time.Now()) {
		writeError(w, http.StatusConflict, "privileged approval is not approved, is expired, or was already consumed")
		return
	}
	if !enabled || policyVersion != currentPolicyVersion || !containsString(allowed, operation) || deviceKeyID == "" {
		writeError(w, http.StatusConflict, "device privileged policy changed or is not enabled")
		return
	}
	if !actorHasExec || !actorActive || !actorCanUseDevice {
		writeError(w, http.StatusForbidden, "approval actor is no longer authorized for this device")
		return
	}
	arguments := json.RawMessage(summary)
	if err := privileged.ValidateArguments(operation, arguments); err != nil {
		writeError(w, http.StatusConflict, "approved operation arguments are invalid")
		return
	}
	digest, err := privileged.ArgumentsDigest(arguments)
	if err != nil || hex.EncodeToString(storedDigest) != digest {
		writeError(w, http.StatusConflict, "approved operation arguments no longer match their approval digest")
		return
	}
	envelope, request, err := h.privilegedSigner.MarshalRequest(privileged.RequestInput{
		UserID: userID, DeviceID: deviceID, DeviceKeyID: deviceKeyID, ActorID: actorID,
		Operation: operation, Arguments: arguments, ApprovalID: r.PathValue("approvalID"), PolicyVersion: policyVersion,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign privileged request")
		return
	}

	result, err := tx.ExecContext(r.Context(), `UPDATE mcp_approvals SET status='consumed',consumed_at=now() WHERE id=$1 AND user_id=$2 AND host_id=$3 AND token_id=$4 AND tool=$5 AND privileged_operation=$5 AND privileged_arguments_sha256=$6 AND privileged_policy_version=$7 AND status='approved' AND expires_at>now() AND consumed_at IS NULL`, r.PathValue("approvalID"), userID, deviceID, actorID, operation, storedDigest, policyVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not consume owner approval")
		return
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		writeError(w, http.StatusConflict, "owner approval was already consumed or changed")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"approval_id": r.PathValue("approvalID"), "request_id": request.RequestID, "key_id": request.KeyID, "actor_id": actorID, "operation": operation, "policy_version": policyVersion, "arguments_sha256": digest})
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'system','privileged.envelope.issued','host',$2,$3::jsonb)`, userID, deviceID, string(metadata)); err != nil {
		writeError(w, http.StatusInternalServerError, "could not audit privileged envelope issuance")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit privileged envelope issuance")
		return
	}
	writeJSON(w, http.StatusCreated, privilegedEnvelopeResponse{ApprovalID: r.PathValue("approvalID"), RequestID: request.RequestID, KeyID: request.KeyID, ExpiresAt: time.Unix(request.ExpiresAt, 0).UTC(), Envelope: envelope})
}
