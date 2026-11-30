package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type dashboardJobEvent struct {
	ID        string    `json:"id"`
	HostID    string    `json:"host_id"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

type dashboardAlertEvent struct {
	ID       int64     `json:"id"`
	HostID   string    `json:"host_id"`
	Key      string    `json:"key"`
	Severity string    `json:"severity"`
	Message  string    `json:"message"`
	Status   string    `json:"status"`
	LastSeen time.Time `json:"last_seen_at"`
}

type dashboardServiceEvent struct {
	HostID      string                    `json:"host_id"`
	CollectedAt time.Time                 `json:"collected_at"`
	Services    []mcpSystemdServiceOutput `json:"services"`
}

type dashboardEventPayload struct {
	Jobs     []dashboardJobEvent     `json:"jobs"`
	Alerts   []dashboardAlertEvent   `json:"alerts"`
	Services []dashboardServiceEvent `json:"services"`
}

func formatSSEMessage(event string, data []byte) string {
	var name strings.Builder
	for _, r := range event {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			name.WriteRune(r)
		}
	}
	if name.Len() == 0 {
		name.WriteString("message")
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", name.String(), strings.ReplaceAll(string(data), "\n", ""))
}

func (h *Handler) loadDashboardEventPayload(ctx context.Context, userID string) (dashboardEventPayload, error) {
	out := dashboardEventPayload{
		Jobs:     make([]dashboardJobEvent, 0),
		Alerts:   make([]dashboardAlertEvent, 0),
		Services: make([]dashboardServiceEvent, 0),
	}
	rows, err := h.db.QueryContext(ctx, "SELECT id,host_id::text,status,updated_at FROM remote_jobs WHERE user_id=$1 ORDER BY updated_at DESC LIMIT 30", userID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var item dashboardJobEvent
		if err := rows.Scan(&item.ID, &item.HostID, &item.Status, &item.UpdatedAt); err != nil {
			rows.Close()
			return out, err
		}
		out.Jobs = append(out.Jobs, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()

	rows, err = h.db.QueryContext(ctx, "SELECT id,host_id::text,alert_key,severity,message,status,last_seen_at FROM resource_alert_events WHERE user_id=$1 AND last_seen_at >= now() - interval '7 days' ORDER BY last_seen_at DESC LIMIT 50", userID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var item dashboardAlertEvent
		if err := rows.Scan(&item.ID, &item.HostID, &item.Key, &item.Severity, &item.Message, &item.Status, &item.LastSeen); err != nil {
			rows.Close()
			return out, err
		}
		out.Alerts = append(out.Alerts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()

	rows, err = h.db.QueryContext(ctx, "SELECT DISTINCT ON (host_id) host_id::text,collected_at,services FROM host_monitoring_samples WHERE user_id=$1 ORDER BY host_id,collected_at DESC", userID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var item dashboardServiceEvent
		var raw []byte
		if err := rows.Scan(&item.HostID, &item.CollectedAt, &raw); err != nil {
			rows.Close()
			return out, err
		}
		if err := json.Unmarshal(raw, &item.Services); err != nil {
			continue
		}
		out.Services = append(out.Services, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	return out, nil
}

func (h *Handler) dashboardEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	payload, err := h.loadDashboardEventPayload(ctx, userID)
	cancel()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load dashboard events")
		return
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not encode dashboard events")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(formatSSEMessage("dashboard.update", encoded))); err != nil {
		return
	}
	flusher.Flush()

	poll := time.NewTicker(5 * time.Second)
	defer poll.Stop()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	last := string(encoded)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-poll.C:
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			next, loadErr := h.loadDashboardEventPayload(ctx, userID)
			cancel()
			if loadErr != nil {
				_, _ = w.Write([]byte(": retry\n\n"))
				flusher.Flush()
				continue
			}
			nextBytes, marshalErr := json.Marshal(next)
			if marshalErr != nil || string(nextBytes) == last {
				continue
			}
			if _, err := w.Write([]byte(formatSSEMessage("dashboard.update", nextBytes))); err != nil {
				return
			}
			flusher.Flush()
			last = string(nextBytes)
		case <-heartbeat.C:
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
