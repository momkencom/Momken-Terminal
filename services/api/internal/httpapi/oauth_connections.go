package httpapi

import (
	"net/http"
	"time"
)

func (h *Handler) listOAuthConnections(w http.ResponseWriter, r *http.Request) {
	userID, err := h.sessionUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
  SELECT c.client_id,c.client_name,max(g.created_at),count(DISTINCT device.host_id)
  FROM oauth_user_grants g
  JOIN oauth_clients c ON c.client_id=g.client_id
  LEFT JOIN LATERAL unnest(g.host_ids) AS device(host_id) ON true
  WHERE g.user_id=$1 AND g.revoked_at IS NULL
  GROUP BY c.client_id,c.client_name
  ORDER BY max(g.created_at) DESC,c.client_name
 `, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load connected applications")
		return
	}
	defer rows.Close()
	connections := make([]map[string]any, 0)
	for rows.Next() {
		var id, name string
		var connectedAt time.Time
		var authorizedDeviceCount int
		if err := rows.Scan(&id, &name, &connectedAt, &authorizedDeviceCount); err != nil {
			writeError(w, 500, "could not load connected applications")
			return
		}
		connections = append(connections, map[string]any{"client_id": id, "client_name": name, "connected_at": connectedAt, "authorized_device_count": authorizedDeviceCount})
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "could not load connected applications")
		return
	}
	writeJSON(w, http.StatusOK, connections)
}

func (h *Handler) disconnectOAuthConnection(w http.ResponseWriter, r *http.Request) {
	if !h.sameOriginWebRequest(r) {
		writeError(w, http.StatusForbidden, "cross-origin request rejected")
		return
	}
	userID, err := h.sessionUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	clientID := r.PathValue("clientID")
	if clientID == "" {
		writeError(w, http.StatusBadRequest, "client_id is required")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, 500, "could not disconnect application")
		return
	}
	defer tx.Rollback()
	// Revoke the durable grant ledger first, then all credentials issued from those families.
	// Keep the global DCR client record so other users can continue using the application.
	if _, err = tx.ExecContext(r.Context(), `
  UPDATE oauth_user_grants SET revoked_at=COALESCE(revoked_at,now())
  WHERE user_id=$1 AND client_id=$2
 `, userID, clientID); err != nil {
		writeError(w, 500, "could not revoke application grants")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
  UPDATE oauth_refresh_tokens SET revoked_at=COALESCE(revoked_at,now())
  WHERE user_id=$1 AND client_id=$2
 `, userID, clientID); err != nil {
		writeError(w, 500, "could not revoke refresh tokens")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
  UPDATE mcp_tokens SET revoked_at=COALESCE(revoked_at,now())
  WHERE user_id=$1 AND (oauth_client_id=$2 OR oauth_family_id IN (
   SELECT family_id FROM oauth_user_grants WHERE user_id=$1 AND client_id=$2
   UNION
   SELECT family_id FROM oauth_refresh_tokens WHERE user_id=$1 AND client_id=$2
  ))
 `, userID, clientID); err != nil {
		writeError(w, 500, "could not revoke access tokens")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
  UPDATE oauth_authorization_codes SET used_at=COALESCE(used_at,now())
  WHERE user_id=$1 AND client_id=$2 AND used_at IS NULL
 `, userID, clientID); err != nil {
		writeError(w, 500, "could not invalidate pending authorization codes")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, 500, "could not finalize application disconnect")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
