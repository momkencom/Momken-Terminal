package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
)

type agentTerminalEvent struct {
	ID   int64  `json:"id"`
	Data string `json:"data"`
}
type agentTerminalNextOutput struct {
	State  string               `json:"state"`
	Cols   int                  `json:"cols"`
	Rows   int                  `json:"rows"`
	Events []agentTerminalEvent `json:"events"`
}

func (h *Handler) agentTerminalOwned(w http.ResponseWriter, r *http.Request) (string, bool) {
	hostID, err := h.authenticateAgent(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid device credential")
		return "", false
	}
	var owned bool
	err = h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM terminal_sessions WHERE id=$1 AND host_id=$2)`, r.PathValue("id"), hostID).Scan(&owned)
	if err != nil || !owned {
		writeError(w, http.StatusNotFound, "terminal session not found for this agent")
		return "", false
	}
	return hostID, true
}
func (h *Handler) agentTerminalOpened(w http.ResponseWriter, r *http.Request) {
	_, ok := h.agentTerminalOwned(w, r)
	if !ok {
		return
	}
	_, err := h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state='active' WHERE id=$1 AND state='connecting'`, r.PathValue("id"))
	if err != nil {
		writeError(w, 500, "could not activate terminal session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) agentTerminalNext(w http.ResponseWriter, r *http.Request) {
	_, ok := h.agentTerminalOwned(w, r)
	if !ok {
		return
	}
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	if cursor < 0 {
		cursor = 0
	}
	var out agentTerminalNextOutput
	err := h.db.QueryRowContext(r.Context(), `SELECT state,cols,rows FROM terminal_sessions WHERE id=$1`, r.PathValue("id")).Scan(&out.State, &out.Cols, &out.Rows)
	if err != nil {
		writeError(w, 404, "terminal session not found")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id,data FROM agent_terminal_io WHERE session_id=$1 AND direction='input' AND id>$2 ORDER BY id LIMIT 128`, r.PathValue("id"), cursor)
	if err != nil {
		writeError(w, 500, "could not read terminal input")
		return
	}
	defer rows.Close()
	out.Events = []agentTerminalEvent{}
	for rows.Next() {
		var item agentTerminalEvent
		if err := rows.Scan(&item.ID, &item.Data); err != nil {
			writeError(w, 500, "could not read terminal input")
			return
		}
		out.Events = append(out.Events, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "could not read terminal input")
		return
	}
	rows.Close()
	if len(out.Events) > 0 {
		_, _ = h.db.ExecContext(r.Context(), `DELETE FROM agent_terminal_io WHERE session_id=$1 AND direction='input' AND id <= $2`, r.PathValue("id"), out.Events[len(out.Events)-1].ID)
	}
	writeJSON(w, 200, out)
}
func (h *Handler) agentTerminalOutput(w http.ResponseWriter, r *http.Request) {
	_, ok := h.agentTerminalOwned(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var in struct {
		Data string `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "invalid terminal output")
		return
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(data) == 0 || len(data) > 16<<10 {
		writeError(w, 400, "invalid terminal output chunk")
		return
	}
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO agent_terminal_io(session_id,direction,data) VALUES($1,'output',$2)`, r.PathValue("id"), in.Data)
	if err != nil {
		writeError(w, 500, "could not store terminal output")
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `DELETE FROM agent_terminal_io WHERE session_id=$1 AND direction='output' AND id < (SELECT COALESCE(MAX(id),0)-20000 FROM agent_terminal_io WHERE session_id=$1 AND direction='output')`, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) agentTerminalClosed(w http.ResponseWriter, r *http.Request) {
	_, ok := h.agentTerminalOwned(w, r)
	if !ok {
		return
	}
	_, err := h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state='closed',ended_at=COALESCE(ended_at,now()) WHERE id=$1`, r.PathValue("id"))
	if err != nil {
		writeError(w, 500, "could not close terminal session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
