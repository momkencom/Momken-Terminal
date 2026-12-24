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
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

type agentEnrollmentInput struct {
	Name   string `json:"name,omitempty"`
	HostID string `json:"host_id"`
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

func validateAgentEnrollmentTarget(hostID, connectionType, authType string) error {
	if strings.TrimSpace(hostID) == "" {
		return errors.New("add an SSH device before enrolling an Agent")
	}
	if connectionType != "ssh" || authType == "agent" {
		return errors.New("select an SSH-only device without an Agent channel")
	}
	return nil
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
	in.HostID = strings.TrimSpace(in.HostID)
	if len(in.Name) > 100 {
		writeError(w, 400, "name must be 100 characters or fewer")
		return
	}
	if in.Name == "" {
		in.Name = strings.TrimSpace(h.appName)
		if in.Name == "" {
			in.Name = "Momken Terminal"
		}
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
	if in.HostID != "" {
		var hostName, connectionType, authType string
		if err := h.db.QueryRowContext(r.Context(), `SELECT name,connection_type,auth_type FROM hosts WHERE id=$1 AND user_id=$2`, in.HostID, userID).Scan(&hostName, &connectionType, &authType); err != nil {
			writeError(w, 404, "SSH device not found")
			return
		}
		if err := validateAgentEnrollmentTarget(in.HostID, connectionType, authType); err != nil {
			writeError(w, 409, err.Error())
			return
		}
		in.Name = hostName
	}
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO agent_enrollments(user_id,name,host_id,code_hash,expires_at) VALUES($1,$2,NULLIF($3,'')::uuid,$4,now()+interval '10 minutes')`, userID, in.Name, in.HostID, agentprotocol.TokenHash(code))
	if err != nil {
		writeError(w, 500, "could not create enrollment")
		return
	}
	appName := strings.TrimSpace(h.appName)
	if appName == "" {
		appName = "Momken Terminal"
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expires_in": 600, "server_url": h.mcpPublicOrigin, "app_name": appName, "install_command": fmt.Sprintf("momken-terminal-agent enroll --server %s --code %s", h.mcpPublicOrigin, code)})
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
	var enrollmentID, userID, linkedHostID, enrollmentName string
	err = tx.QueryRowContext(r.Context(), `SELECT id::text,user_id::text,COALESCE(host_id::text,''),name FROM agent_enrollments WHERE code_hash=$1 AND consumed_at IS NULL AND expires_at>now() FOR UPDATE`, agentprotocol.TokenHash(in.Code)).Scan(&enrollmentID, &userID, &linkedHostID, &enrollmentName)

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
	if linkedHostID != "" {
		err = tx.QueryRowContext(r.Context(), `UPDATE hosts SET connection_type='hybrid',agent_token_hash=$3,agent_last_seen_at=NULL,agent_version=NULL WHERE id=$1 AND user_id=$2 AND connection_type='ssh' AND agent_token_hash IS NULL RETURNING id::text`, linkedHostID, userID, agentprotocol.TokenHash(token)).Scan(&hostID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusConflict, "SSH device already has an Agent channel or is no longer available")
			return
		}
	} else {
		err = tx.QueryRowContext(r.Context(), `INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,agent_token_hash) VALUES($1,$2,'agent-managed',22,'agent','agent','agent',$3) RETURNING id::text`, userID, enrollmentName, agentprotocol.TokenHash(token)).Scan(&hostID)
	}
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
	err := h.db.QueryRowContext(r.Context(), `UPDATE hosts SET agent_last_seen_at=now(),agent_version=COALESCE(NULLIF($2,''),agent_version) WHERE agent_token_hash=$1 AND connection_type IN ('agent','hybrid') RETURNING id::text`, agentprotocol.TokenHash(auth), r.Header.Get("X-Momken-Agent-Version")).Scan(&hostID)
	return hostID, err
}

func (h *Handler) agentNext(w http.ResponseWriter, r *http.Request) {
	hostID, err := h.authenticateAgent(r)
	if err != nil {
		writeError(w, 401, "invalid device credential")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='cancelled',completed_at=now(),error='cancelled before Agent accepted task',payload=CASE WHEN task_kind='job_exec' THEN '{}'::jsonb ELSE payload END WHERE host_id=$1 AND state='cancel_requested'`, hostID)
	var item agentCommandResult
	err = h.db.QueryRowContext(r.Context(), `WITH next AS (SELECT id FROM agent_commands WHERE host_id=$1 AND state='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1) UPDATE agent_commands c SET state='running',started_at=now() FROM next WHERE c.id=next.id RETURNING c.id::text,c.command,c.timeout_seconds,c.task_kind,c.payload`, hostID).Scan(&item.ID, &item.Command, &item.TimeoutSeconds, &item.TaskKind, &item.Payload)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeError(w, 500, "could not retrieve command")
		return
	}
	if item.TaskKind == "local_mcp_discover" || item.TaskKind == "local_mcp_call" {
		var payload struct {
			EnvironmentCiphertext string `json:"environment_ciphertext"`
			ArgsCiphertext        string `json:"args_ciphertext"`
		}
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='failed',error='Local MCP task payload is invalid',completed_at=now(),payload='{}'::jsonb WHERE id=$1 AND host_id=$2 AND state='running'`, item.ID, hostID)
			writeError(w, http.StatusInternalServerError, "could not prepare local MCP task")
			return
		}
		plain, decryptErr := secretbox.DecryptBytes(h.encryptionKey, payload.EnvironmentCiphertext)
		if decryptErr != nil {
			_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='failed',error='Local MCP environment could not be decrypted',completed_at=now(),payload='{}'::jsonb WHERE id=$1 AND host_id=$2 AND state='running'`, item.ID, hostID)
			writeError(w, http.StatusInternalServerError, "could not prepare local MCP task")
			return
		}
		var environment map[string]string
		if err := json.Unmarshal(plain, &environment); err != nil {
			clear(plain)
			_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='failed',error='Local MCP environment payload is invalid',completed_at=now(),payload='{}'::jsonb WHERE id=$1 AND host_id=$2 AND state='running'`, item.ID, hostID)
			writeError(w, http.StatusInternalServerError, "could not prepare local MCP environment")
			return
		}
		clear(plain)
		argsPlain, argsErr := secretbox.DecryptBytes(h.encryptionKey, payload.ArgsCiphertext)
		if argsErr != nil {
			clear(environment)
			_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='failed',error='Local MCP arguments could not be decrypted',completed_at=now(),payload='{}'::jsonb WHERE id=$1 AND host_id=$2 AND state='running'`, item.ID, hostID)
			writeError(w, http.StatusInternalServerError, "could not prepare local MCP arguments")
			return
		}
		var args []string
		if err := json.Unmarshal(argsPlain, &args); err != nil || len(args) > 64 {
			clear(argsPlain)
			clear(environment)
			_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='failed',error='Local MCP arguments payload is invalid',completed_at=now(),payload='{}'::jsonb WHERE id=$1 AND host_id=$2 AND state='running'`, item.ID, hostID)
			writeError(w, http.StatusInternalServerError, "could not prepare local MCP arguments")
			return
		}
		clear(argsPlain)
		for _, arg := range args {
			if len(arg) > 64<<10 || strings.ContainsRune(arg, 0) {
				clear(environment)
				writeError(w, 500, "local MCP arguments exceed limits")
				return
			}
		}
		var decoded map[string]any
		if err := json.Unmarshal(item.Payload, &decoded); err != nil {
			clear(environment)
			writeError(w, 500, "could not prepare local MCP task")
			return
		}
		decoded["environment"] = environment
		decoded["args"] = args
		delete(decoded, "environment_ciphertext")
		delete(decoded, "args_ciphertext")
		item.Payload, _ = json.Marshal(decoded)
		clear(environment)
		for i := range args {
			args[i] = ""
		}
		clear(args)
	}
	if item.TaskKind == "job_exec" {
		job, decryptErr := decryptAgentJobPayload(h.encryptionKey, item.Payload)
		if decryptErr != nil {
			_, _ = h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state='failed',error='Agent job payload could not be prepared',completed_at=now(),payload='{}'::jsonb WHERE id=$1 AND host_id=$2 AND state='running'`, item.ID, hostID)
			writeError(w, http.StatusInternalServerError, "could not prepare Agent job")
			return
		}
		clear(item.Payload)
		item.Payload, _ = json.Marshal(job)
		clear(job.Environment)
	}
	writeJSON(w, 200, item)
}

func (h *Handler) agentTaskStatus(w http.ResponseWriter, r *http.Request) {
	hostID, err := h.authenticateAgent(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid device credential")
		return
	}
	var state string
	if err := h.db.QueryRowContext(r.Context(), `SELECT state FROM agent_commands WHERE id=$1 AND host_id=$2`, r.PathValue("id"), hostID).Scan(&state); err != nil {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": state == "cancel_requested" || state == "cancelled"})
}

func (h *Handler) agentResult(w http.ResponseWriter, r *http.Request) {
	hostID, err := h.authenticateAgent(r)
	if err != nil {
		writeError(w, 401, "invalid device credential")
		return
	}
	var in agentResultInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAgentResultRequestBodyBytes)).Decode(&in); err != nil {
		writeError(w, 400, "invalid command result")
		return
	}
	var taskKind string
	var storedPayload []byte
	var taskState string
	if err := h.db.QueryRowContext(r.Context(), `SELECT task_kind,payload,state FROM agent_commands WHERE id=$1 AND host_id=$2 AND state IN ('running','cancel_requested')`, in.ID, hostID).Scan(&taskKind, &storedPayload, &taskState); err != nil {
		writeError(w, 404, "command not found")
		return
	}
	maxOutputBytes := 8 << 20
	if taskKind == "fs_download" {
		maxOutputBytes = maxAgentResultOutputBytes
	}
	if len(in.Output) > maxOutputBytes {
		writeError(w, 400, fmt.Sprintf("agent task output exceeds %d MiB", maxOutputBytes>>20))
		return
	}
	if taskKind == "local_mcp_discover" || taskKind == "local_mcp_call" {
		var protected struct {
			EnvironmentCiphertext string `json:"environment_ciphertext"`
			ArgsCiphertext        string `json:"args_ciphertext"`
		}
		if err := json.Unmarshal(storedPayload, &protected); err != nil {
			writeError(w, 500, "could not validate local MCP result")
			return
		}
		secrets := map[string]string{}
		envBytes, err := secretbox.DecryptBytes(h.encryptionKey, protected.EnvironmentCiphertext)
		if err != nil {
			writeError(w, 500, "could not validate local MCP result")
			return
		}
		var environment map[string]string
		if err := json.Unmarshal(envBytes, &environment); err != nil {
			clear(envBytes)
			writeError(w, 500, "could not validate local MCP result")
			return
		}
		clear(envBytes)
		for key, value := range environment {
			secrets[key] = value
		}
		clear(environment)
		argBytes, err := secretbox.DecryptBytes(h.encryptionKey, protected.ArgsCiphertext)
		if err != nil {
			for k := range secrets {
				secrets[k] = ""
			}
			clear(secrets)
			writeError(w, 500, "could not validate local MCP result")
			return
		}
		var args []string
		if err := json.Unmarshal(argBytes, &args); err != nil {
			clear(argBytes)
			for k := range secrets {
				secrets[k] = ""
			}
			clear(secrets)
			writeError(w, 500, "could not validate local MCP result")
			return
		}
		clear(argBytes)
		for i, value := range args {
			secrets[fmt.Sprintf("argv_%d", i)] = value
			args[i] = ""
		}
		clear(args)
		in.Output, in.Error = redactAgentJobResult(in.Output, in.Error, secrets)
		for key := range secrets {
			secrets[key] = ""
		}
		clear(secrets)
	}
	if taskKind == "job_exec" {
		job, decryptErr := decryptAgentJobPayload(h.encryptionKey, storedPayload)
		if decryptErr != nil {
			writeError(w, http.StatusInternalServerError, "could not validate Agent job result")
			return
		}
		in.Output, in.Error = redactAgentJobResult(in.Output, in.Error, job.Environment)
		clear(job.Environment)
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE agent_commands SET state=CASE WHEN state='cancel_requested' THEN 'cancelled' WHEN $3<>'' THEN 'failed' ELSE 'completed' END,output=$4,exit_code=$5,error=CASE WHEN state='cancel_requested' THEN 'cancelled' ELSE $3 END,completed_at=now(),payload=CASE WHEN task_kind IN ('job_exec','local_mcp_discover','local_mcp_call') THEN '{}'::jsonb ELSE payload END WHERE id=$1 AND host_id=$2 AND state IN ('running','cancel_requested')`, in.ID, hostID, in.Error, in.Output, in.ExitCode)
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

func (h *Handler) hybridAgentHeartbeatFresh(ctx context.Context, hostID, userID string) (bool, error) {
	var connectionType string
	var fresh bool
	err := h.db.QueryRowContext(ctx, `SELECT connection_type,COALESCE(agent_last_seen_at>now()-interval '20 seconds',false) FROM hosts WHERE id=$1 AND user_id=$2`, hostID, userID).Scan(&connectionType, &fresh)
	if err != nil {
		return false, err
	}
	if connectionType != "hybrid" {
		return true, nil
	}
	return fresh, nil
}

func (h *Handler) runAgentCommand(ctx context.Context, hostID, userID, command string, timeout time.Duration) (string, int, error) {
	if err := agentprotocol.ValidateCommand(command); err != nil {
		return "", -1, err
	}
	timeout = agentprotocol.ClampTimeout(timeout)
	var id string
	err := h.db.QueryRowContext(ctx, "INSERT INTO agent_commands(host_id,user_id,command,timeout_seconds) VALUES($1,$2,$3,$4) RETURNING id::text", hostID, userID, command, int(timeout.Seconds())).Scan(&id)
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
			var state, output, commandErr string
			var code *int
			err := h.db.QueryRowContext(ctx, "SELECT state,output,exit_code,error FROM agent_commands WHERE id=$1", id).Scan(&state, &output, &code, &commandErr)
			if err == nil {
				if state == "completed" {
					if code == nil {
						return output, 0, nil
					}
					return output, *code, nil
				}
				if state == "failed" {
					return output, -1, errors.New(commandErr)
				}
				if state == "running" {
					_, _ = h.db.ExecContext(ctx, "UPDATE agent_commands SET state='expired',completed_at=now(),error='Agent execution outcome unknown' WHERE id=$1 AND state='running'", id)
					return "", -1, fmt.Errorf("%w: command was accepted by Agent but no result arrived", errAgentExecutionUnknown)
				}
			}
			res, updateErr := h.db.ExecContext(ctx, "UPDATE agent_commands SET state='expired',completed_at=now() WHERE id=$1 AND state='queued'", id)
			if updateErr != nil {
				return "", -1, updateErr
			}
			if n, _ := res.RowsAffected(); n == 0 {
				var currentState string
				if stateErr := h.db.QueryRowContext(ctx, "SELECT state FROM agent_commands WHERE id=$1", id).Scan(&currentState); stateErr == nil && currentState == "running" {
					return "", -1, fmt.Errorf("%w: command was accepted by Agent at timeout", errAgentExecutionUnknown)
				}
			}
			return "", -1, fmt.Errorf("%w: command was not accepted before timeout", errAgentUnavailable)
		case <-ticker.C:
			var state, output, commandErr string
			var code *int
			err := h.db.QueryRowContext(ctx, "SELECT state,output,exit_code,error FROM agent_commands WHERE id=$1", id).Scan(&state, &output, &code, &commandErr)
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
				if commandErr == "Agent execution outcome unknown" {
					return output, -1, errAgentExecutionUnknown
				}
				return output, -1, errAgentUnavailable
			}
			if state == "queued" {
				fresh, heartbeatErr := h.hybridAgentHeartbeatFresh(ctx, hostID, userID)
				if heartbeatErr != nil {
					return "", -1, heartbeatErr
				}
				if !fresh {
					res, updateErr := h.db.ExecContext(ctx, "UPDATE agent_commands SET state='expired',completed_at=now() WHERE id=$1 AND state='queued'", id)
					if updateErr != nil {
						return "", -1, updateErr
					}
					if n, _ := res.RowsAffected(); n == 1 {
						return "", -1, fmt.Errorf("%w: Agent heartbeat is stale before command acceptance", errAgentUnavailable)
					}
				}
			}
		}
	}
}

func (h *Handler) runAgentTask(ctx context.Context, hostID, userID, kind string, payload any, timeout time.Duration) (string, error) {
	capability, supported := capabilityForAgentTask(kind)
	if !supported || !agentSupportsCapability(capability) {
		return "", fmt.Errorf("%w: task %q", errAgentCapabilityUnsupported, kind)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	maxPayloadBytes := 8 << 20
	if kind == "fs_upload" {
		maxPayloadBytes = maxAgentTaskPayloadBytes
	}
	if len(data) > maxPayloadBytes {
		return "", fmt.Errorf("agent task payload exceeds %d MiB", maxPayloadBytes>>20)
	}
	seconds := int(agentprotocol.ClampTimeout(timeout).Seconds())
	var id string
	err = h.db.QueryRowContext(ctx, "INSERT INTO agent_commands(host_id,user_id,command,timeout_seconds,task_kind,payload) VALUES($1,$2,'',$3,$4,$5::jsonb) RETURNING id::text", hostID, userID, seconds, kind, string(data)).Scan(&id)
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
			_, _ = h.db.ExecContext(context.Background(), `UPDATE agent_commands SET state=CASE WHEN state='queued' THEN 'cancelled' ELSE 'cancel_requested' END,completed_at=CASE WHEN state='queued' THEN now() ELSE completed_at END,error=CASE WHEN state='queued' THEN 'cancelled before Agent accepted task' ELSE error END,payload=CASE WHEN state='queued' AND task_kind='job_exec' THEN '{}'::jsonb ELSE payload END WHERE id=$1 AND state IN ('queued','running')`, id)
			return "", ctx.Err()
		case <-deadline.C:
			var state, output, taskErr string
			err := h.db.QueryRowContext(ctx, "SELECT state,output,error FROM agent_commands WHERE id=$1", id).Scan(&state, &output, &taskErr)
			if err == nil {
				if state == "completed" {
					return output, nil
				}
				if state == "failed" {
					if strings.HasPrefix(taskErr, "unsupported agent task ") {
						return "", fmt.Errorf("%w: %s", errAgentCapabilityUnsupported, taskErr)
					}
					return "", errors.New(taskErr)
				}
				if state == "running" {
					_, _ = h.db.ExecContext(ctx, "UPDATE agent_commands SET state='expired',completed_at=now(),error='Agent execution outcome unknown' WHERE id=$1 AND state='running'", id)
					return "", fmt.Errorf("%w: task was accepted by Agent but no result arrived", errAgentExecutionUnknown)
				}
			}
			res, updateErr := h.db.ExecContext(ctx, "UPDATE agent_commands SET state='expired',completed_at=now() WHERE id=$1 AND state='queued'", id)
			if updateErr != nil {
				return "", updateErr
			}
			if n, _ := res.RowsAffected(); n == 0 {
				var currentState string
				if stateErr := h.db.QueryRowContext(ctx, "SELECT state FROM agent_commands WHERE id=$1", id).Scan(&currentState); stateErr == nil && currentState == "running" {
					return "", fmt.Errorf("%w: task was accepted by Agent at timeout", errAgentExecutionUnknown)
				}
			}
			return "", fmt.Errorf("%w: task was not accepted before timeout", errAgentUnavailable)
		case <-ticker.C:
			var state, output, taskErr string
			err := h.db.QueryRowContext(ctx, "SELECT state,output,error FROM agent_commands WHERE id=$1", id).Scan(&state, &output, &taskErr)
			if err != nil {
				return "", err
			}
			if state == "completed" {
				return output, nil
			}
			if state == "failed" {
				if strings.HasPrefix(taskErr, "unsupported agent task ") {
					return "", fmt.Errorf("%w: %s", errAgentCapabilityUnsupported, taskErr)
				}
				return "", errors.New(taskErr)
			}
			if state == "expired" {
				if taskErr == "Agent execution outcome unknown" {
					return output, errAgentExecutionUnknown
				}
				return "", errAgentUnavailable
			}
			if state == "queued" {
				fresh, heartbeatErr := h.hybridAgentHeartbeatFresh(ctx, hostID, userID)
				if heartbeatErr != nil {
					return "", heartbeatErr
				}
				if !fresh {
					res, updateErr := h.db.ExecContext(ctx, "UPDATE agent_commands SET state='expired',completed_at=now() WHERE id=$1 AND state='queued'", id)
					if updateErr != nil {
						return "", updateErr
					}
					if n, _ := res.RowsAffected(); n == 1 {
						return "", fmt.Errorf("%w: Agent heartbeat is stale before task acceptance", errAgentUnavailable)
					}
				}
			}
		}
	}
}

type updateHostNameInput struct {
	Name string `json:"name"`
}

// updateHostName changes only the user-facing device label. Connection details,
// credentials, host identity and Agent enrollment remain untouched.
func (h *Handler) updateHostName(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input updateHostNameInput
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid device name payload")
		return
	}
	if strings.TrimSpace(input.Name) == "" || len([]rune(strings.TrimSpace(input.Name))) > 100 {
		writeError(w, http.StatusBadRequest, "device name must contain between 1 and 100 characters")
		return
	}
	name := strings.TrimSpace(input.Name)
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE hosts SET name=$1 WHERE id=$2 AND user_id=$3`, name, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update device name")
		return
	}
	updated, _ := result.RowsAffected()
	if updated == 0 {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'device.renamed','host',$2,jsonb_build_object('name',$3))`, userID, r.PathValue("id"), name)
	writeJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id"), "name": name})
}

func (h *Handler) deleteHost(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	var activeSessions int
	if err := h.db.QueryRowContext(r.Context(), `SELECT count(*) FROM terminal_sessions WHERE host_id=$1 AND user_id=$2 AND state IN ('connecting','active')`, r.PathValue("id"), userID).Scan(&activeSessions); err != nil {
		writeError(w, http.StatusInternalServerError, "could not check active device sessions")
		return
	}
	if activeSessions > 0 {
		writeError(w, http.StatusConflict, "close active terminal sessions before deleting this device")
		return
	}
	var connectionType string
	if err := h.db.QueryRowContext(r.Context(), `SELECT connection_type FROM hosts WHERE id=$1 AND user_id=$2`, r.PathValue("id"), userID).Scan(&connectionType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "device not found")
		} else {
			writeError(w, http.StatusInternalServerError, "could not load device")
		}
		return
	}
	result, err := h.db.ExecContext(r.Context(), `DELETE FROM hosts WHERE id=$1 AND user_id=$2`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete device")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'device.deleted','host',$2,jsonb_build_object('connection_type',$3))`, userID, r.PathValue("id"), connectionType)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeAgent(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, 500, "local user is not initialized")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE hosts SET connection_type='ssh',agent_token_hash=NULL,agent_last_seen_at=NULL,agent_version=NULL WHERE id=$1 AND user_id=$2 AND connection_type='hybrid' AND agent_token_hash IS NOT NULL`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, 500, "could not revoke agent")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		result, err = h.db.ExecContext(r.Context(), `DELETE FROM hosts WHERE id=$1 AND user_id=$2 AND connection_type='agent'`, r.PathValue("id"), userID)
		if err != nil {
			writeError(w, 500, "could not revoke agent")
			return
		}
		n, _ = result.RowsAffected()
	}
	if n == 0 {
		writeError(w, 404, "agent device not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
