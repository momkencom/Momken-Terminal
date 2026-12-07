package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (h *Handler) dockerContainerAction(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var input struct {
		Resource string `json:"resource"`
		Action   string `json:"action"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || strings.TrimSpace(input.Resource) == "" {
		writeError(w, http.StatusBadRequest, "invalid Docker action payload")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	command, err := dockerActionCommand(input.Resource, input.Action)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	started := time.Now()
	output, code, truncated, runErr := h.runMonitoringCommand(r.Context(), host, command, 20*time.Second)
	duration := time.Since(started).Milliseconds()
	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'docker.container.'||$2,'host',$3,$4::jsonb)`, userID, input.Action, host.ID, mustJSON(map[string]any{"container": input.Resource, "exit_code": code, "duration_ms": duration, "output_bytes": len(output)}))
	if runErr != nil {
		writeError(w, http.StatusBadGateway, "Docker command could not be completed: "+runErr.Error())
		return
	}
	if code != 0 || truncated {
		writeError(w, http.StatusBadGateway, "Docker action failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resource": input.Resource, "action": input.Action, "output": output, "duration_ms": duration})
}

func (h *Handler) dockerContainerInspect(w http.ResponseWriter, r *http.Request) {
	command, err := dockerInspectCommand(r.PathValue("resource"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	output, code, truncated, err := h.runMonitoringCommand(r.Context(), host, command, 15*time.Second)
	if err != nil || code != 0 || truncated {
		writeError(w, http.StatusBadGateway, "could not inspect Docker container")
		return
	}
	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'docker.container.inspected','host',$2,$3::jsonb)`, userID, host.ID, mustJSON(map[string]any{"container": r.PathValue("resource"), "output_bytes": len(output)}))
	writeJSON(w, http.StatusOK, map[string]string{"resource": r.PathValue("resource"), "inspect": output})
}

func (h *Handler) dockerContainerLogs(w http.ResponseWriter, r *http.Request) {
	tail := 100
	if raw := r.URL.Query().Get("tail"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid log tail")
			return
		}
		tail = value
	}
	command, err := dockerLogsCommand(r.PathValue("resource"), tail)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	output, code, truncated, err := h.runMonitoringCommand(r.Context(), host, command, 15*time.Second)
	if err != nil || code != 0 || truncated {
		writeError(w, http.StatusBadGateway, "could not read Docker container logs")
		return
	}
	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'docker.container.logs_read','host',$2,$3::jsonb)`, userID, host.ID, mustJSON(map[string]any{"container": r.PathValue("resource"), "tail": tail, "output_bytes": len(output)}))
	writeJSON(w, http.StatusOK, map[string]string{"resource": r.PathValue("resource"), "logs": output})
}

func mustJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}
