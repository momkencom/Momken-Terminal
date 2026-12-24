package httpapi

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/externalmcp"
)

func (h *Handler) refreshExternalMCPIntegrationTools(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}

	var endpoint, authMode string
	err = h.db.QueryRowContext(r.Context(), `
		SELECT endpoint_url, auth_mode
		FROM mcp_external_integrations
		WHERE id = $1 AND owner_user_id = $2 AND state <> 'revoked'`,
		r.PathValue("id"), userID).Scan(&endpoint, &authMode)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "integration not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load external MCP integration")
		return
	}
	if authMode != "none" {
		writeError(w, http.StatusConflict, "this integration authentication mode is not supported yet")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	discovered, err := externalmcp.DiscoverTools(ctx, endpoint, nil)
	if err != nil {
		_, _ = h.db.ExecContext(r.Context(), `
			UPDATE mcp_external_integrations
			SET state = 'error', last_error_code = 'handshake_failed', updated_at = now()
			WHERE id = $1 AND owner_user_id = $2`, r.PathValue("id"), userID)
		writeError(w, http.StatusBadGateway, "external MCP handshake or tool discovery failed")
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not begin tool discovery update")
		return
	}
	defer tx.Rollback()

	names := make([]string, 0, len(discovered))
	for _, tool := range discovered {
		if _, err = tx.ExecContext(r.Context(), `
			INSERT INTO mcp_external_integration_tools
				(integration_id, tool_name, tool_description, input_schema, enabled)
			VALUES ($1, $2, $3, $4::jsonb, false)
			ON CONFLICT (integration_id, tool_name) DO UPDATE
			SET tool_description = EXCLUDED.tool_description,
			    enabled = CASE
			      WHEN mcp_external_integration_tools.input_schema = EXCLUDED.input_schema
			      THEN mcp_external_integration_tools.enabled
			      ELSE false
			    END,
			    input_schema = EXCLUDED.input_schema,
			    discovered_at = now()`,
			r.PathValue("id"), tool.Name, tool.Description, string(tool.InputSchema)); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save discovered tools")
			return
		}
		names = append(names, tool.Name)
	}
	if _, err = tx.ExecContext(r.Context(), `
		DELETE FROM mcp_external_integration_tools
		WHERE integration_id = $1 AND NOT (tool_name = ANY($2::text[]))`,
		r.PathValue("id"), names); err != nil {
		writeError(w, http.StatusInternalServerError, "could not remove stale discovered tools")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		UPDATE mcp_external_integrations
		SET state = 'connected', last_handshake_at = now(),
		    last_error_code = '', updated_at = now()
		WHERE id = $1 AND owner_user_id = $2`, r.PathValue("id"), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update integration state")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, 'mcp.external_integration.tools_discovered', 'mcp_external_integration', $2,
		        jsonb_build_object('tool_count', $3))`, userID, r.PathValue("id"), len(discovered)); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record tool discovery")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit tool discovery")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"integration_id": r.PathValue("id"),
		"tool_count":     len(discovered),
		"tools":          discovered,
	})
}
