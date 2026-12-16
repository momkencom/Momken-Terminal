package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/localmcp"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

type localMCPDiscoveredTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// replaceLocalMCPToolCatalog commits a discovered catalog as one snapshot.
// Tools removed by the backend are deleted, so their previous allowlist grants
// cannot remain callable. Existing grants are preserved only for names still present.
func (h *Handler) replaceLocalMCPToolCatalog(ctx context.Context, serverID string, tools []localMCPDiscoveredTool) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		if strings.TrimSpace(tool.Name) == "" || len(tool.Name) > 256 || len(tool.Description) > 4096 || len(tool.InputSchema) > 64<<10 {
			return errors.New("local MCP tool metadata exceeds allowed limits")
		}
		var schema any
		if len(tool.InputSchema) == 0 {
			schema = map[string]any{"type": "object"}
		} else if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			return errors.New("local MCP tool schema is invalid")
		}
		schemaJSON, err := json.Marshal(schema)
		if err != nil {
			return errors.New("local MCP tool schema is invalid")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO local_mcp_server_tools(server_id,tool_name,tool_description,input_schema,enabled,discovered_at)
			VALUES($1,$2,$3,$4::jsonb,FALSE,now())
			ON CONFLICT(server_id,tool_name) DO UPDATE SET tool_description=EXCLUDED.tool_description,input_schema=EXCLUDED.input_schema,discovered_at=now()`,
			serverID, tool.Name, tool.Description, string(schemaJSON)); err != nil {
			return err
		}
		names = append(names, tool.Name)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_mcp_server_tools
		WHERE server_id=$1 AND NOT (tool_name = ANY($2::text[]))`, serverID, names); err != nil {
		return err
	}
	return tx.Commit()
}

type localMCPServerInput struct {
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Target           localmcp.Target   `json:"target"`
	HostID           string            `json:"host_id"`
	Command          string            `json:"command"`
	Args             []string          `json:"args"`
	WorkingDirectory string            `json:"working_directory"`
	Environment      map[string]string `json:"environment"`
	ApprovalRequired bool              `json:"approval_required"`
}
type localMCPServerResponse struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	Target           localmcp.Target `json:"target"`
	HostID           string          `json:"host_id,omitempty"`
	Command          string          `json:"command"`
	WorkingDirectory string          `json:"working_directory,omitempty"`
	Enabled          bool            `json:"enabled"`
	ApprovalRequired bool            `json:"approval_required"`
	State            string          `json:"state"`
	LastSeenAt       *time.Time      `json:"last_seen_at,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (h *Handler) localMCPUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.db == nil || len(h.encryptionKey) != 32 {
		writeError(w, http.StatusServiceUnavailable, "local MCP server storage is not configured")
		return "", false
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return "", false
	}
	return userID, true
}

func decodeLocalMCPInput(w http.ResponseWriter, r *http.Request) (localMCPServerInput, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 320<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input localMCPServerInput
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid local MCP server payload")
		return input, false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return input, false
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 100 || len(input.Description) > 1000 {
		writeError(w, http.StatusBadRequest, "name and description are invalid")
		return input, false
	}
	if err := localmcp.ValidateDefinition(localmcp.Definition{
		Target: input.Target, HostID: input.HostID, Command: input.Command,
		Args: input.Args, WorkingDirectory: input.WorkingDirectory, Environment: input.Environment,
	}); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return input, false
	}
	return input, true
}

func (h *Handler) listLocalMCPServers(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT s.id::text,s.name,s.description,s.target,COALESCE(s.host_id::text,''),s.command,s.working_directory,s.enabled,s.approval_required,COALESCE(rt.state,'stopped'),rt.last_seen_at,s.created_at,s.updated_at
		FROM local_mcp_servers s LEFT JOIN local_mcp_server_runtime rt ON rt.server_id=s.id
		WHERE s.owner_user_id=$1 ORDER BY s.updated_at DESC LIMIT 200`, userID)
	if err != nil {
		writeError(w, 500, "could not load local MCP servers")
		return
	}
	defer rows.Close()
	items := make([]localMCPServerResponse, 0)
	for rows.Next() {
		var item localMCPServerResponse
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Target, &item.HostID, &item.Command, &item.WorkingDirectory, &item.Enabled, &item.ApprovalRequired, &item.State, &item.LastSeenAt, &item.CreatedAt, &item.UpdatedAt); err != nil {
			writeError(w, 500, "could not load local MCP servers")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "could not load local MCP servers")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) createLocalMCPServer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	input, ok := decodeLocalMCPInput(w, r)
	if !ok {
		return
	}
	if input.Target == localmcp.TargetDevice {
		var hostOwner string
		var agentTokenHash sql.NullString
		err := h.db.QueryRowContext(r.Context(), `SELECT user_id::text,agent_token_hash FROM hosts WHERE id=$1`, input.HostID).Scan(&hostOwner, &agentTokenHash)
		if errors.Is(err, sql.ErrNoRows) || hostOwner != userID || !agentTokenHash.Valid {
			writeError(w, http.StatusBadRequest, "device must be an enrolled Agent device owned by this user")
			return
		}
	}
	envJSON, err := json.Marshal(input.Environment)
	if err != nil {
		writeError(w, 400, "invalid environment")
		return
	}
	ciphertext, err := secretbox.Encrypt(h.encryptionKey, string(envJSON))
	if err != nil {
		writeError(w, 500, "could not encrypt environment")
		return
	}
	argsJSON, err := json.Marshal(input.Args)
	if err != nil {
		writeError(w, 400, "invalid arguments")
		return
	}
	argsCiphertext, err := secretbox.Encrypt(h.encryptionKey, string(argsJSON))
	if err != nil {
		writeError(w, 500, "could not encrypt process arguments")
		return
	}
	var item localMCPServerResponse
	err = h.db.QueryRowContext(r.Context(), `INSERT INTO local_mcp_servers(owner_user_id,name,description,target,host_id,command,args_ciphertext,working_directory,environment_ciphertext,approval_required)
		VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,$6,$7,$8,$9,$10)
		RETURNING id::text,name,description,target,host_id::text,command,working_directory,enabled,approval_required,created_at,updated_at`,
		userID, input.Name, input.Description, string(input.Target), input.HostID, input.Command, argsCiphertext, input.WorkingDirectory, ciphertext, input.ApprovalRequired).
		Scan(&item.ID, &item.Name, &item.Description, &item.Target, &item.HostID, &item.Command, &item.WorkingDirectory, &item.Enabled, &item.ApprovalRequired, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, 409, "a local MCP server with this name already exists")
			return
		}
		writeError(w, 500, "could not create local MCP server")
		return
	}
	item.State = "stopped"
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO local_mcp_server_runtime(server_id,state) VALUES($1,'stopped') ON CONFLICT(server_id) DO NOTHING`, item.ID)
	metadata, _ := json.Marshal(map[string]any{"target": item.Target, "host_id": item.HostID, "name": item.Name})
	if _, err := h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','local_mcp_server.created','local_mcp_server',$2,$3::jsonb)`, userID, item.ID, string(metadata)); err != nil {
		_, _ = h.db.ExecContext(r.Context(), `DELETE FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, item.ID, userID)
		writeError(w, 500, "could not record local MCP server audit")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) deleteLocalMCPServer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	var name string
	if err := h.db.QueryRowContext(r.Context(), `SELECT name FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, r.PathValue("id"), userID).Scan(&name); errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "local MCP server not found")
		return
	} else if err != nil {
		writeError(w, 500, "could not load local MCP server")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"name": name})
	if _, err := h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','local_mcp_server.deleted','local_mcp_server',$2,$3::jsonb)`, userID, r.PathValue("id"), string(metadata)); err != nil {
		writeError(w, 500, "could not record local MCP server audit")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `DELETE FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, 500, "could not delete local MCP server")
		return
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		writeError(w, 404, "local MCP server not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setLocalMCPServerEnabled(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	enabled := strings.HasSuffix(r.URL.Path, "/enable")
	var target localmcp.Target
	var hostID string
	err := h.db.QueryRowContext(r.Context(), `SELECT target,COALESCE(host_id::text,'') FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, r.PathValue("id"), userID).Scan(&target, &hostID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "local MCP server not found")
		return
	}
	if err != nil {
		writeError(w, 500, "could not load local MCP server")
		return
	}
	if enabled {
		if target == localmcp.TargetTerminalHost {
			if !hostLocalMCPRunnerConfigured() {
				writeError(w, 503, "terminal-host MCP runner is not provisioned or its private socket is unavailable")
				return
			}
		} else {
			var enrolled bool
			if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2 AND connection_type IN ('hybrid','agent') AND agent_token_hash IS NOT NULL)`, hostID, userID).Scan(&enrolled); err != nil || !enrolled {
				writeError(w, 409, "device Agent enrollment is unavailable")
				return
			}
		}
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE local_mcp_servers SET enabled=$3,updated_at=now() WHERE id=$1 AND owner_user_id=$2`, r.PathValue("id"), userID, enabled)
	if err != nil {
		writeError(w, 500, "could not update local MCP server state")
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		writeError(w, 404, "local MCP server not found")
		return
	}
	action := "local_mcp_server.disabled"
	if enabled {
		action = "local_mcp_server.enabled"
	}
	metadata, _ := json.Marshal(map[string]any{"target": target, "host_id": hostID})
	if _, err := h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user',$2,'local_mcp_server',$3,$4::jsonb)`, userID, action, r.PathValue("id"), string(metadata)); err != nil {
		writeError(w, 500, "could not record local MCP server audit")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "enabled": enabled})
}

func (h *Handler) listLocalMCPServerTools(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2)`, r.PathValue("id"), userID).Scan(&exists); err != nil || !exists {
		writeError(w, 404, "local MCP server not found")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT tool_name,tool_description,input_schema,enabled,discovered_at FROM local_mcp_server_tools WHERE server_id=$1 ORDER BY tool_name LIMIT 100`, r.PathValue("id"))
	if err != nil {
		writeError(w, 500, "could not load local MCP tools")
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var name, description string
		var schema []byte
		var enabled bool
		var discovered time.Time
		if err := rows.Scan(&name, &description, &schema, &enabled, &discovered); err != nil {
			writeError(w, 500, "could not load local MCP tools")
			return
		}
		var parsed any
		if err := json.Unmarshal(schema, &parsed); err != nil {
			writeError(w, 500, "stored local MCP schema is invalid")
			return
		}
		items = append(items, map[string]any{"name": name, "description": description, "input_schema": parsed, "enabled": enabled, "discovered_at": discovered})
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "could not load local MCP tools")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) setLocalMCPToolEnabled(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	var input struct {
		Enabled bool `json:"enabled"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, 400, "invalid tool allowlist payload")
		return
	}
	name := r.PathValue("toolName")
	if strings.TrimSpace(name) == "" || len(name) > 256 {
		writeError(w, 400, "invalid local MCP tool name")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE local_mcp_server_tools t SET enabled=$4 FROM local_mcp_servers s WHERE t.server_id=s.id AND s.id=$1 AND s.owner_user_id=$2 AND t.tool_name=$3`, r.PathValue("id"), userID, name, input.Enabled)
	if err != nil {
		writeError(w, 500, "could not update local MCP tool allowlist")
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		writeError(w, 404, "local MCP server tool not found")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"tool_name": name, "enabled": input.Enabled})
	if _, err := h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','local_mcp_tool.allowlist_changed','local_mcp_server',$2,$3::jsonb)`, userID, r.PathValue("id"), string(metadata)); err != nil {
		writeError(w, 500, "could not record local MCP allowlist audit")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tool_name": name, "enabled": input.Enabled})
}

func decryptLocalMCPArgs(key []byte, ciphertext string) ([]string, error) {
	plain, err := secretbox.DecryptBytes(key, ciphertext)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	var args []string
	if err := json.Unmarshal(plain, &args); err != nil {
		return nil, err
	}
	if len(args) > localmcp.MaxArgs {
		return nil, errors.New("stored local MCP arguments exceed limit")
	}
	for _, arg := range args {
		if len(arg) > localmcp.MaxArgBytes || strings.ContainsRune(arg, 0) {
			return nil, errors.New("stored local MCP argument is invalid")
		}
	}
	if args == nil {
		args = []string{}
	}
	return args, nil
}

func (h *Handler) refreshLocalMCPServerTools(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w, r)
	if !ok {
		return
	}
	var target localmcp.Target
	var hostID, command, workingDirectory, envCiphertext, argsCiphertext string
	var enabled bool
	err := h.db.QueryRowContext(r.Context(), `SELECT target,COALESCE(host_id::text,''),command,args_ciphertext,working_directory,environment_ciphertext,enabled FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, r.PathValue("id"), userID).Scan(&target, &hostID, &command, &argsCiphertext, &workingDirectory, &envCiphertext, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "local MCP server not found")
		return
	}
	if err != nil {
		writeError(w, 500, "could not load local MCP server")
		return
	}
	if !enabled {
		writeError(w, 409, "local MCP server is disabled")
		return
	}
	var output string
	if target == localmcp.TargetDevice {
		var connectionType string
		var online bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT connection_type,COALESCE(agent_last_seen_at>now()-interval '90 seconds',false) FROM hosts WHERE id=$1 AND user_id=$2`, hostID, userID).Scan(&connectionType, &online); err != nil || !online || (connectionType != "hybrid" && connectionType != "agent") {
			writeError(w, 409, "local MCP device Agent is offline or not enrolled")
			return
		}
		output, err = h.runAgentTask(r.Context(), hostID, userID, "local_mcp_discover", map[string]any{"command": command, "args_ciphertext": argsCiphertext, "working_directory": workingDirectory, "environment_ciphertext": envCiphertext}, 30*time.Second)
	} else if target == localmcp.TargetTerminalHost {
		output, err = h.runTerminalHostLocalMCP(r.Context(), r.PathValue("id"), command, argsCiphertext, workingDirectory, envCiphertext, "tools/list", "", nil)
	} else {
		writeError(w, 400, "unsupported local MCP target")
		return
	}
	if err != nil {
		writeError(w, 502, "could not discover local MCP tools: "+err.Error())
		return
	}
	var discovered struct {
		Tools []localMCPDiscoveredTool `json:"tools"`
	}
	if err := json.Unmarshal([]byte(output), &discovered); err != nil {
		writeError(w, 502, "Agent returned an invalid local MCP tools catalog")
		return
	}
	if len(discovered.Tools) > 100 {
		writeError(w, 502, "local MCP server exposed more than 100 tools")
		return
	}
	if err := h.replaceLocalMCPToolCatalog(r.Context(), r.PathValue("id"), discovered.Tools); err != nil {
		writeError(w, 500, "could not atomically update discovered local MCP tools")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"discovered_count": len(discovered.Tools)})
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','local_mcp_server.tools_refreshed','local_mcp_server',$2,$3::jsonb)`, userID, r.PathValue("id"), string(metadata))
	writeJSON(w, http.StatusOK, map[string]any{"server_id": r.PathValue("id"), "discovered_count": len(discovered.Tools), "tools_require_owner_allowlist": true})
}
