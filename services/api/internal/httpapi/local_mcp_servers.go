package httpapi

import (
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

type localMCPServerInput struct {
	Name string `json:"name"`
	Description string `json:"description"`
	Target localmcp.Target `json:"target"`
	HostID string `json:"host_id"`
	Command string `json:"command"`
	Args []string `json:"args"`
	WorkingDirectory string `json:"working_directory"`
	Environment map[string]string `json:"environment"`
	ApprovalRequired bool `json:"approval_required"`
}
type localMCPServerResponse struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Description string `json:"description"`
	Target localmcp.Target `json:"target"`
	HostID string `json:"host_id,omitempty"`
	Command string `json:"command"`
	Args []string `json:"args"`
	WorkingDirectory string `json:"working_directory,omitempty"`
	Enabled bool `json:"enabled"`
	ApprovalRequired bool `json:"approval_required"`
	State string `json:"state"`
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
	if !ok { return }
	rows, err := h.db.QueryContext(r.Context(), `SELECT s.id::text,s.name,s.description,s.target,COALESCE(s.host_id::text,''),s.command,s.args,s.working_directory,s.enabled,s.approval_required,COALESCE(rt.state,'stopped'),rt.last_seen_at,s.created_at,s.updated_at
		FROM local_mcp_servers s LEFT JOIN local_mcp_server_runtime rt ON rt.server_id=s.id
		WHERE s.owner_user_id=$1 ORDER BY s.updated_at DESC LIMIT 200`, userID)
	if err != nil { writeError(w, 500, "could not load local MCP servers"); return }
	defer rows.Close()
	items := make([]localMCPServerResponse, 0)
	for rows.Next() {
		var item localMCPServerResponse
		var args []byte
		if err := rows.Scan(&item.ID,&item.Name,&item.Description,&item.Target,&item.HostID,&item.Command,&args,&item.WorkingDirectory,&item.Enabled,&item.ApprovalRequired,&item.State,&item.LastSeenAt,&item.CreatedAt,&item.UpdatedAt); err != nil {
			writeError(w, 500, "could not load local MCP servers"); return
		}
		if err := json.Unmarshal(args,&item.Args); err != nil { writeError(w,500,"stored server definition is invalid"); return }
		if item.Args == nil { item.Args = []string{} }
		items = append(items,item)
	}
	if err := rows.Err(); err != nil { writeError(w,500,"could not load local MCP servers"); return }
	writeJSON(w,http.StatusOK,items)
}

func (h *Handler) createLocalMCPServer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w,r)
	if !ok { return }
	input, ok := decodeLocalMCPInput(w,r)
	if !ok { return }
	if input.Target == localmcp.TargetTerminalHost {
		writeError(w,http.StatusServiceUnavailable,"terminal-host local MCP runtime is not provisioned; host-local execution is disabled")
		return
	}
	var hostOwner string
	var agentTokenHash sql.NullString
	err := h.db.QueryRowContext(r.Context(), `SELECT user_id::text,agent_token_hash FROM hosts WHERE id=$1`,input.HostID).Scan(&hostOwner,&agentTokenHash)
	if errors.Is(err,sql.ErrNoRows) || hostOwner != userID || !agentTokenHash.Valid {
		writeError(w,http.StatusBadRequest,"device must be an enrolled Agent device owned by this user")
		return
	}
	envJSON, err := json.Marshal(input.Environment)
	if err != nil { writeError(w,400,"invalid environment"); return }
	ciphertext, err := secretbox.Encrypt(h.encryptionKey,string(envJSON))
	if err != nil { writeError(w,500,"could not encrypt environment"); return }
	argsJSON, err := json.Marshal(input.Args)
	if err != nil { writeError(w,400,"invalid arguments"); return }
	var item localMCPServerResponse
	var args []byte
	err = h.db.QueryRowContext(r.Context(), `INSERT INTO local_mcp_servers(owner_user_id,name,description,target,host_id,command,args,working_directory,environment_ciphertext,approval_required)
		VALUES($1,$2,$3,'device',$4,$5,$6::jsonb,$7,$8,$9)
		RETURNING id::text,name,description,target,host_id::text,command,args,working_directory,enabled,approval_required,created_at,updated_at`,
		userID,input.Name,input.Description,input.HostID,input.Command,string(argsJSON),input.WorkingDirectory,ciphertext,input.ApprovalRequired).
		Scan(&item.ID,&item.Name,&item.Description,&item.Target,&item.HostID,&item.Command,&args,&item.WorkingDirectory,&item.Enabled,&item.ApprovalRequired,&item.CreatedAt,&item.UpdatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()),"unique") { writeError(w,409,"a local MCP server with this name already exists"); return }
		writeError(w,500,"could not create local MCP server"); return
	}
	if err := json.Unmarshal(args,&item.Args); err != nil { writeError(w,500,"could not read saved server arguments"); return }
	item.State = "stopped"
	_, _ = h.db.ExecContext(r.Context(),`INSERT INTO local_mcp_server_runtime(server_id,state) VALUES($1,'stopped') ON CONFLICT(server_id) DO NOTHING`,item.ID)
	metadata, _ := json.Marshal(map[string]any{"target": item.Target, "host_id": item.HostID, "name": item.Name})
	if _, err := h.db.ExecContext(r.Context(),`INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','local_mcp_server.created','local_mcp_server',$2,$3::jsonb)`,userID,item.ID,string(metadata)); err != nil {
		_, _ = h.db.ExecContext(r.Context(),`DELETE FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`,item.ID,userID)
		writeError(w,500,"could not record local MCP server audit")
		return
	}
	writeJSON(w,http.StatusCreated,item)
}

func (h *Handler) deleteLocalMCPServer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.localMCPUser(w,r)
	if !ok { return }
	var name string
	if err := h.db.QueryRowContext(r.Context(),`SELECT name FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`,r.PathValue("id"),userID).Scan(&name); errors.Is(err,sql.ErrNoRows) {
		writeError(w,404,"local MCP server not found"); return
	} else if err != nil { writeError(w,500,"could not load local MCP server"); return }
	metadata, _ := json.Marshal(map[string]any{"name": name})
	if _, err := h.db.ExecContext(r.Context(),`INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'user','local_mcp_server.deleted','local_mcp_server',$2,$3::jsonb)`,userID,r.PathValue("id"),string(metadata)); err != nil {
		writeError(w,500,"could not record local MCP server audit"); return
	}
	result, err := h.db.ExecContext(r.Context(),`DELETE FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`,r.PathValue("id"),userID)
	if err != nil { writeError(w,500,"could not delete local MCP server"); return }
	count, err := result.RowsAffected()
	if err != nil || count == 0 { writeError(w,404,"local MCP server not found"); return }
	w.WriteHeader(http.StatusNoContent)
}
