package httpapi

import (
	"database/sql"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type externalMCPIntegration struct {
	ID            string     `json:"id"`
	ProviderKey   string     `json:"provider_key"`
	DisplayName   string     `json:"display_name"`
	EndpointURL   string     `json:"endpoint_url"`
	Transport     string     `json:"transport"`
	AuthMode      string     `json:"auth_mode"`
	State         string     `json:"state"`
	LastHandshake *time.Time `json:"last_handshake_at"`
	LastErrorCode string     `json:"last_error_code"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func validateExternalMCPEndpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 || len(raw) > 2048 {
		return "", errors.New("endpoint URL must be between 1 and 2048 characters")
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Opaque != "" {
		return "", errors.New("endpoint must be an absolute HTTPS URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("endpoint URL must not contain credentials, query parameters, or fragments")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || net.ParseIP(host) != nil || strings.Contains(host, "%") {
		return "", errors.New("endpoint must use a public DNS hostname, not an IP address")
	}
	if port := u.Port(); port != "" && port != "443" {
		return "", errors.New("endpoint must use HTTPS port 443")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		host == "metadata.google.internal" {
		return "", errors.New("local and metadata hostnames are not allowed")
	}
	return u.String(), nil
}

func (h *Handler) createExternalMCPIntegration(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ProviderKey string `json:"provider_key"`
		DisplayName string `json:"display_name"`
		EndpointURL string `json:"endpoint_url"`
	}
	if err := decodeRemoteJSON(w, r, &input); err != nil {
		return
	}
	input.ProviderKey = strings.TrimSpace(input.ProviderKey)
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if input.ProviderKey == "" || len(input.ProviderKey) > 80 ||
		input.DisplayName == "" || len(input.DisplayName) > 120 {
		writeError(w, http.StatusBadRequest, "provider_key and display_name are required and must be within limits")
		return
	}
	endpoint, err := validateExternalMCPEndpoint(input.EndpointURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not begin integration creation")
		return
	}
	defer tx.Rollback()
	var item externalMCPIntegration
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO mcp_external_integrations
			(owner_user_id, provider_key, display_name, endpoint_url, transport, auth_mode, state)
		VALUES ($1, $2, $3, $4, 'streamable_http', 'none', 'needs_configuration')
		RETURNING id::text, provider_key, display_name, endpoint_url, transport, auth_mode,
		          state, last_handshake_at, last_error_code, created_at, updated_at`,
		userID, input.ProviderKey, input.DisplayName, endpoint).
		Scan(&item.ID, &item.ProviderKey, &item.DisplayName, &item.EndpointURL,
			&item.Transport, &item.AuthMode, &item.State, &item.LastHandshake,
			&item.LastErrorCode, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create external MCP integration")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, 'mcp.external_integration.created', 'mcp_external_integration', $2,
		        jsonb_build_object('provider_key', $3))`, userID, item.ID, item.ProviderKey); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record integration creation")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit integration creation")
		return
	}
	writeJSON(w, http.StatusCreated, item)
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
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not begin integration disconnect")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `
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
	if _, err = tx.ExecContext(r.Context(), `
		INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, 'mcp.external_integration.disconnected', 'mcp_external_integration', $2, '{}'::jsonb)`,
		userID, r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record integration disconnect")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit integration disconnect")
		return
	}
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
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not begin integration tool update")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `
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
		err := tx.QueryRowContext(r.Context(), `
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
	if _, err = tx.ExecContext(r.Context(), `
		INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, 'mcp.external_integration.tool_policy_updated', 'mcp_external_integration', $2,
		        jsonb_build_object('tool_name', $3, 'enabled', $4))`,
		userID, r.PathValue("id"), r.PathValue("toolName"), input.Enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record integration tool policy update")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit integration tool update")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tool_name": r.PathValue("toolName"), "enabled": input.Enabled})
}
