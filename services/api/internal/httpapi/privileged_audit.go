package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

type privilegedAuditEvent struct {
	ID        int64           `json:"id"`
	Action    string          `json:"action"`
	Metadata  json.RawMessage `json:"metadata"`
	CreatedAt time.Time       `json:"created_at"`
}

func (h *Handler) listPrivilegedAudit(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.ownedPrivilegedPolicyHost(w, r)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id,action,metadata,created_at FROM audit_events WHERE user_id=$1 AND resource_type='host' AND resource_id=$2 AND action LIKE 'privileged.%' ORDER BY created_at DESC LIMIT 100`, userID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load privileged audit history")
		return
	}
	defer rows.Close()
	items := make([]privilegedAuditEvent, 0)
	for rows.Next() {
		var item privilegedAuditEvent
		if err := rows.Scan(&item.ID, &item.Action, &item.Metadata, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read privileged audit history")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read privileged audit history")
		return
	}
	writeJSON(w, http.StatusOK, items)
}
