package httpapi

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/agentprotocol"
)

type agentEnrollmentInput struct {
	Name string `json:"name"`
}
type agentEnrollInput struct {
	Code    string `json:"code"`
	Version string `json:"version"`
}
type agentCommandResult struct {
	ID             string          `json:"id"`
	Command        string          `json:"command"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	TaskKind       string          `json:"task_kind"`
	Payload        json.RawMessage `json:"payload"`
}
type agentResultInput struct {
	ID       string `json:"id"`
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
	Error    string `json:"error"`
}

func randomAgentSecret(prefix string, bytes int) (string, error) {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

func (h *Handler) createAgentEnrollment(w http.ResponseWriter, r *http.Request) {
	var in agentEnrollmentInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, 400, "invalid enrollment payload")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		writeError(w, 400, "device name is required (max 100 characters)")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, 500, "local user is not initialized")
		return
	}
	code, err := randomAgentSecret("mtenroll_", 24)
	if err != nil {
		writeError(w, 500, "could not create enrollment code")
		return
	}
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO agent_enrollments(user_id,name,code_hash,expires_at) VALUES($1,$2,$3,now()+interval '10 minutes')`, userID, in.Name, agentprotocol.TokenHash(code))
	if err != nil {
		writeError(w, 500, "could not create enrollment")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expires_in": 600, "server_url": h.mcpPublicOrigin, "install_command": fmt.Sprintf("momken-terminal-agent enroll --server %s --code %s", h.mcpPublicOrigin, code)})
}

func (h *Handler) enrollAgent(w http.ResponseWriter, r *http.Request) {
	var in agentEnrollInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, 400, "invalid enrollment payload")
		return
	}
	if !strings.HasPrefix(in.Code, "mtenroll_") {
		writeError(w, 400, "invalid enrollment code")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, 500, "could not start enrollment")
		return
	}
	defer tx.Rollback()
	var enrollmentID, userID, name string
	err = tx.QueryRowContext(r.Context(), `SELECT id::text,user_id::text,name FROM agent_enrollments WHERE code_hash=$1 AND consumed_at IS NULL AND expires_at>now() FOR UPDATE`, agentprotocol.TokenHash(in.Code)).Scan(&enrollmentID, &userID, &name)

	if err != nil {
		writeError(w, 401, "enrollment code is invalid, expired, or already used")
		return
	}
	token, err := randomAgentSecret("mta_", 36)
	if err != nil {
		writeError(w, 500, "could not issue device credential")
		return
	}
	var hostID string
	err = tx.QueryRowContext(r.Context(), `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,agent_token_hash,notes) VALUES($1,$2,'agent',22,'agent','agent','agent',$3,'Outbound Momken Terminal Agent') RETURNING id::text`, userID, name, agentprotocol.TokenHash(token)).Scan(&hostID)
	if err != nil {
		writeError(w, 500, "could not register device")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE agent_enrollments SET consumed_at=now() WHERE id=$1`, enrollmentID); err != nil {
		writeError(w, 500, "could not complete enrollment")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, 500, "could not complete enrollment")
		return
	}
	writeJSON(w, 201, map[string]any{"device_id": hostID, "device_token": token, "poll_interval_seconds": 5, "message": "Device enrolled. Store this token securely; it is shown only once."})
}

func (h *Handler) authenticateAgent(r *http.Request) (string, error) {
	auth := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if auth == "" || auth == r.Header.Get("Authorization") {
		return "", errors.New("missing agent bearer token")
	}
	var hostID string
	err := h.db.QueryRowContext(r.Context(), `UPDATE hosts SET agent_last_seen_at=now(),agent_version=COALESCE(NULLIF($2,''),agent_version) WHERE agent_token_hash=$1 AND connection_type='agent' RETURNING id::text`, agentprotocol.TokenHash(auth), r.Header.Get("X-Momken-Agent-Version")).Scan(&hostID)
	return hostID, err
}

func (h *Handler) agentNext(w http.ResponseWriter, r *http.Request) {
	hostID, err := h.authenticateAgent(r)
	if err != nil {
		writeError(w, 401, "invalid device credential")
		return
	}
	var item agentCommandResult
	err = h.db.QueryRowContext(r.Context(), `WITH next AS (SELECT id FROM agent_commands WHERE host_id=$1 AND state='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1) UPDATE agent_commands c SET state='running',started_at=now() FROM next WHERE c.id=next.id RETURNING c.id::text,c.command,c.timeout_seconds,c.task_kind,c.payload`, hostID).Scan(&item.ID, &item.Command, &item.TimeoutSeconds)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeError(w, 500, "could not retrieve command")
		return
	}
	writeJSON(w, 200, item)
}

func (h *Handler) agentResult(w http.ResponseWriter, r *http.Request) {
	hostID, err := h.authenticateAgent(r)
	if err != nil {
		writeError(w, 401, "invalid device credential")
		return
	}
	var in agentResultInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20)).Decode(&in); err != nil {
		writeError(w, 400, "invalid command result")
		return
	}
	if len(in.Output) > 8<<20 {
		writeError(w, 400, "agent task output exceeds 8 MiB")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state=CASE WHEN $3<>'' THEN 'failed' ELSE 'completed' END,output=$4,exit_code=$5,error=$3,completed_at=now() WHERE id=$1 AND host_id=$2 AND state='running'`, in.ID, hostID, in.Error, in.Output, in.ExitCode)
	if err != nil {
		writeError(w, 500, "could not save command result")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		writeError(w, 404, "command not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) runAgentCommand(ctx context.Context, hostID, userID, command string, timeout time.Duration) (string, int, error) {
	if err := agentprotocol.ValidateCommand(command); err != nil {
		return "", -1, err
	}
	timeout = agentprotocol.ClampTimeout(timeout)
	var id string
	err := h.db.QueryRowContext(ctx, `INSERT INTO agent_commands(host_id,user_id,command,timeout_seconds) VALUES($1,$2,$3,$4) RETURNING id::text`, hostID, userID, command, int(timeout.Seconds())).Scan(&id)
	if err != nil {
		return "", -1, err
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(timeout + 20*time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", -1, ctx.Err()
		case <-deadline.C:
			_, _ = h.db.ExecContext(ctx, `UPDATE agent_commands SET state='expired',completed_at=now() WHERE id=$1 AND state IN ('queued','running')`, id)
			return "", -1, errors.New("agent command timed out or device is offline")
		case <-ticker.C:
			var state, output, commandErr string
			var code *int
			err := h.db.QueryRowContext(ctx, `SELECT state,output,exit_code,error FROM agent_commands WHERE id=$1`, id).Scan(&state, &output, &code, &commandErr)
			if err != nil {
				return "", -1, err
			}
			if state == "completed" {
				if code == nil {
					return output, 0, nil
				}
				return output, *code, nil
			}
			if state == "failed" {
				return output, -1, errors.New(commandErr)
			}
			if state == "expired" {
				return output, -1, errors.New("agent command expired")
			}
		}
	}
}

func (h *Handler) runAgentTask(ctx context.Context, hostID, userID, kind string, payload any, timeout time.Duration) (string, error) {
	if kind == "" || kind == "exec" {
		return "", errors.New("filesystem task kind is required")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if len(data) > 8<<20 {
		return "", errors.New("agent task payload exceeds 8 MiB")
	}
	seconds := int(agentprotocol.ClampTimeout(timeout).Seconds())
	var id string
	err = h.db.QueryRowContext(ctx, `INSERT INTO agent_commands(host_id,user_id,command,timeout_seconds,task_kind,payload) VALUES($1,$2,'',$3,$4,$5::jsonb) RETURNING id::text`, hostID, userID, seconds, kind, string(data)).Scan(&id)
	if err != nil {
		return "", err
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(timeout + 20*time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			_, _ = h.db.ExecContext(ctx, `UPDATE agent_commands SET state='expired',completed_at=now() WHERE id=$1 AND state IN ('queued','running')`, id)
			return "", errors.New("agent task timed out or device is offline")
		case <-ticker.C:
			var state, output, taskErr string
			var code *int
			err := h.db.QueryRowContext(ctx, `SELECT state,output,exit_code,error FROM agent_commands WHERE id=$1`, id).Scan(&state, &output, &code, &taskErr)
			if err != nil {
				return "", err
			}
			if state == "completed" {
				return output, nil
			}
			if state == "failed" {
				return "", errors.New(taskErr)
			}
			if state == "expired" {
				return "", errors.New("agent task expired")
			}
		}
	}
}

func (h *Handler) revokeAgent(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, 500, "local user is not initialized")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `DELETE FROM hosts WHERE id=$1 AND user_id=$2 AND connection_type='agent'`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, 500, "could not revoke agent")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		writeError(w, 404, "agent device not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
