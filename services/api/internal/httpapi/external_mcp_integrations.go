package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
)

type externalMCPIntegration struct {
	ID             string    `json:"id"`
	ProviderKey    string    `json:"provider_key"`
	DisplayName    string    `json:"display_name"`
	EndpointURL    string    `json:"endpoint_url"`
	Transport      string    `json:"transport"`
	AuthMode       string    `json:"auth_mode"`
	State          string    `json:"state"`
	LastHandshake  *time.Time `json:"last_handshake_at"`
	LastErrorCode  string    `json:"last_error_code"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (h *Handler) listExternalMCPIntegrations(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text, provider_key, display_name, endpoint_url, transport, auth_mode,
		       state, last_handshake_at, last_error_code, created_at, updated_at
		FROM mcp_external_integrations
		WHERE owner_user_id = $1
		ORDER BY created_at DESC`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list external MCP integrations")
		return
	}
	defer rows.Close()
	items := make([]externalMCPIntegration, 0)
	for rows.Next() {
		var item externalMCPIntegration
		if err := rows.Scan(&item.ID, &item.ProviderKey, &item.DisplayName, &item.EndpointURL,
			&item.Transport, &item.AuthMode, &item.State, &item.LastHandshake,
			&item.LastErrorCode, &item.CreatedAt, &item.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read external MCP integrations")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read external MCP integrations")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) deleteExternalMCPIntegration(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `
		DELETE FROM mcp_external_integrations
		WHERE id = $1 AND owner_user_id = $2`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not disconnect external MCP integration")
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify integration removal")
		return
	}
	if count == 0 {
		writeError(w, http.StatusNotFound, "integration not found")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `
		INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, 'mcp.external_integration.disconnected', 'mcp_external_integration', $2, '{}'::jsonb)`,
		userID, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

type externalMCPTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"input_schema"`
	Enabled     bool   `json:"enabled"`
}

func (h *Handler) listExternalMCPIntegrationTools(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT t.tool_name, t.tool_description, t.input_schema, t.enabled
		FROM mcp_external_integration_tools t
		JOIN mcp_external_integrations i ON i.id = t.integration_id
		WHERE i.id = $1 AND i.owner_user_id = $2
		ORDER BY t.tool_name`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list integration tools")
		return
	}
	defer rows.Close()
	items := make([]externalMCPTool, 0)
	for rows.Next() {
		var item externalMCPTool
		if err := rows.Scan(&item.Name, &item.Description, &item.InputSchema, &item.Enabled); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read integration tools")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read integration tools")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) setExternalMCPIntegrationToolEnabled(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	var input struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeRemoteJSON(w, r, &input); err != nil {
		return
	}
	result, err := h.db.ExecContext(r.Context(), `
		UPDATE mcp_external_integration_tools t
		SET enabled = $1
		FROM mcp_external_integrations i
		WHERE t.integration_id = i.id
		  AND i.id = $2 AND i.owner_user_id = $3 AND t.tool_name = $4`,
		input.Enabled, r.PathValue("id"), userID, r.PathValue("toolName"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update integration tool")
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify integration tool update")
		return
	}
	if count == 0 {
		// Distinguish a missing/foreign integration without leaking its existence.
		var exists bool
		err := h.db.QueryRowContext(r.Context(), `
			SELECT EXISTS (SELECT 1 FROM mcp_external_integrations
			 WHERE id = $1 AND owner_user_id = $2)`, r.PathValue("id"), userID).Scan(&exists)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusInternalServerError, "could not verify integration ownership")
			return
		}
		if !exists {
			writeError(w, http.StatusNotFound, "integration not found")
			return
		}
		writeError(w, http.StatusNotFound, "integration tool not found")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `
		INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, 'mcp.external_integration.tool_policy_updated', 'mcp_external_integration', $2,
		        jsonb_build_object('tool_name', $3, 'enabled', $4))`,
		userID, r.PathValue("id"), r.PathValue("toolName"), input.Enabled)
	writeJSON(w, http.StatusOK, map[string]any{"tool_name": r.PathValue("toolName"), "enabled": input.Enabled})
}
