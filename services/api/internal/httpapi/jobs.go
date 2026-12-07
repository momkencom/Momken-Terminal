package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type webJobInput struct {
	HostID         string            `json:"host_id"`
	Command        string            `json:"command"`
	TimeoutSeconds int               `json:"timeout_seconds"`
	Environment    string            `json:"environment,omitempty"`
	SecretRefs     map[string]string `json:"secret_refs,omitempty"`
}

func validateWebJobInput(hostID, command string, timeoutSeconds int) error {
	if strings.TrimSpace(hostID) == "" {
		return errors.New("host_id is required")
	}
	if strings.TrimSpace(command) == "" || len(command) > 16<<10 || strings.ContainsRune(command, '\x00') {
		return errors.New("command must be non-empty and at most 16 KiB")
	}
	if timeoutSeconds < 0 || timeoutSeconds > 60 {
		return errors.New("timeout_seconds must be between 1 and 60")
	}
	return nil
}

func (h *Handler) listWebJobs(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	out, err := h.listRemoteJobs(r.Context(), userID, "", 30)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read job history")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) startWebJob(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, (16<<10)+(64<<10)+4096)
	var input webJobInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid job payload")
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	input.Environment = normalizeJobEnvironment(input.Environment)
	if input.Environment != "" && !supportedSecretEnvironments[input.Environment] {
		writeError(w, http.StatusBadRequest, "unsupported job environment")
		return
	}
	if err := validateJobSecretBindings(input.SecretRefs); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateWebJobInput(input.HostID, input.Command, input.TimeoutSeconds); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	host, err := loadOwnedHostConfig(r.Context(), h.db, h.encryptionKey, userID, input.HostID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, "could not load owned SSH host")
		return
	}
	secretEnvironment, secretIDs, err := h.resolveJobSecretBindings(r.Context(), userID, input.HostID, input.Environment, input.SecretRefs)
	if err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	timeout := 60 * time.Second
	if input.TimeoutSeconds > 0 {
		timeout = time.Duration(input.TimeoutSeconds) * time.Second
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create job id")
		return
	}
	id := hex.EncodeToString(raw)
	jobCtx, cancel := context.WithTimeout(context.Background(), timeout)
	job := &mcpJob{ID: id, OwnerID: userID, HostID: input.HostID, Command: input.Command, Status: "running", StartedAt: time.Now(), cancel: cancel}
	h.mcpJobMu.Lock()
	active := 0
	for _, existing := range h.mcpJobs {
		if existing.OwnerID == userID && (existing.Status == "running" || existing.Status == "stopping") {
			active++
		}
	}
	if active >= 10 {
		h.mcpJobMu.Unlock()
		cancel()
		writeError(w, http.StatusTooManyRequests, "at most ten active jobs per user")
		return
	}
	if err := h.persistRemoteJob(r.Context(), job); err != nil {
		h.mcpJobMu.Unlock()
		cancel()
		writeError(w, http.StatusInternalServerError, "could not persist job")
		return
	}
	h.mcpJobs[id] = job
	h.mcpJobMu.Unlock()
	sum := sha256.Sum256([]byte(input.Command))
	secretIDsJSON, _ := json.Marshal(secretIDs)
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'job.started','host',$2,jsonb_build_object('job_id',$3,'command_sha256',$4,'timeout_seconds',$5,'environment',$6,'secret_ids',$7::jsonb))`, userID, input.HostID, id, hex.EncodeToString(sum[:]), int(timeout.Seconds()), input.Environment, string(secretIDsJSON))
	go func() {
		defer clear(secretEnvironment)
		channel, channelErr := deviceChannelForHost(host, CapabilityCommandExecution)
		var output string
		var code int
		var runErr error
		if channelErr != nil {
			runErr = channelErr
		} else if channel == "agent" {
			var payload json.RawMessage
			payload, runErr = encryptAgentJobPayload(h.encryptionKey, input.Command, secretEnvironment)
			if runErr == nil {
				output, runErr = h.runAgentTask(jobCtx, input.HostID, userID, "job_exec", json.RawMessage(payload), timeout)
			}
			code = 0
		} else {
			output, code, _, runErr = h.sessions.RunCommandWithEnv(jobCtx, host, input.Command, timeout, secretEnvironment)
		}
		finished := time.Now()
		h.mcpJobMu.Lock()
		defer h.mcpJobMu.Unlock()
		job.Output, job.ExitCode, job.FinishedAt = boundJobText(redactSecretValues(output, secretEnvironment), maxJobOutputBytes), code, &finished
		if runErr != nil {
			job.Error = redactSecretValues(runErr.Error(), secretEnvironment)
			if errors.Is(runErr, context.Canceled) {
				job.Status = "stopped"
			} else {
				job.Status = "failed"
			}
		} else {
			job.Status = "finished"
		}
		cancel()
		_ = h.persistRemoteJob(context.Background(), job)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": "running"})
}

func (h *Handler) getWebJob(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	job, err := h.loadRemoteJob(r.Context(), r.PathValue("id"), userID, "")
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read job")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *Handler) stopWebJob(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	job, err := h.loadRemoteJob(r.Context(), r.PathValue("id"), userID, "")
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read job")
		return
	}
	if job.Status != "running" {
		writeError(w, http.StatusConflict, fmt.Sprintf("job is %s", job.Status))
		return
	}
	h.mcpJobMu.Lock()
	active := h.mcpJobs[job.ID]
	if active == nil || active.cancel == nil {
		h.mcpJobMu.Unlock()
		writeError(w, http.StatusConflict, "job is no longer running in this API process")
		return
	}
	active.Status = "stopping"
	active.cancel()
	h.mcpJobMu.Unlock()
	stopping, err := h.markRemoteJobStopping(r.Context(), job.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not persist stop request")
		return
	}
	if !stopping {
		writeError(w, http.StatusConflict, "job has already finished")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'job.stop_requested','host',$2,jsonb_build_object('job_id',$3))`, userID, job.HostID, job.ID)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": job.ID, "status": "stopping"})
}

const maxJobOutputBytes = 256 << 10

func boundJobText(value string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if len(value) <= limit {
		return value
	}
	if limit == 0 {
		return ""
	}
	return value[len(value)-limit:]
}

func (h *Handler) markRemoteJobStopping(ctx context.Context, id string) (bool, error) {
	result, err := h.db.ExecContext(ctx, `UPDATE remote_jobs SET status='stopping',updated_at=now() WHERE id=$1 AND status='running'`, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (h *Handler) persistRemoteJob(ctx context.Context, job *mcpJob) error {
	var tokenID any
	if job.TokenID != "" {
		tokenID = job.TokenID
	}
	_, err := h.db.ExecContext(ctx, `INSERT INTO remote_jobs(id,user_id,mcp_token_id,host_id,command,status,output,exit_code,error,started_at,finished_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,now()) ON CONFLICT(id) DO UPDATE SET status=EXCLUDED.status,output=EXCLUDED.output,exit_code=EXCLUDED.exit_code,error=EXCLUDED.error,finished_at=EXCLUDED.finished_at,updated_at=now()`, job.ID, job.OwnerID, tokenID, job.HostID, job.Command, job.Status, boundJobText(job.Output, maxJobOutputBytes), job.ExitCode, boundJobText(job.Error, 4000), job.StartedAt, job.FinishedAt)
	return err
}

func scanRemoteJob(scanner interface{ Scan(...any) error }) (*mcpJob, error) {
	job := &mcpJob{}
	var tokenID sql.NullString
	var finished sql.NullTime
	err := scanner.Scan(&job.ID, &job.OwnerID, &tokenID, &job.HostID, &job.Command, &job.Status, &job.Output, &job.ExitCode, &job.Error, &job.StartedAt, &finished)
	if err != nil {
		return nil, err
	}
	if tokenID.Valid {
		job.TokenID = tokenID.String
	}
	if finished.Valid {
		job.FinishedAt = &finished.Time
	}
	return job, nil
}

const remoteJobColumns = `id,user_id::text,COALESCE(mcp_token_id::text,''),host_id::text,command,status,output,exit_code,error,started_at,finished_at`

func (h *Handler) loadRemoteJob(ctx context.Context, id, userID, tokenID string) (*mcpJob, error) {
	query := `SELECT ` + remoteJobColumns + ` FROM remote_jobs WHERE id=$1 AND user_id=$2 AND ($3='' OR mcp_token_id::text=$3)`
	return scanRemoteJob(h.db.QueryRowContext(ctx, query, id, userID, tokenID))
}

func (h *Handler) listRemoteJobs(ctx context.Context, userID, tokenID string, limit int) ([]mcpJob, error) {
	query := `SELECT ` + remoteJobColumns + ` FROM remote_jobs WHERE user_id=$1 AND ($2='' OR mcp_token_id::text=$2) ORDER BY started_at DESC LIMIT $3`
	rows, err := h.db.QueryContext(ctx, query, userID, tokenID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]mcpJob, 0)
	for rows.Next() {
		job, err := scanRemoteJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *job)
	}
	return out, rows.Err()
}
