package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
)

type monitoringSnapshot struct {
	CollectedAt time.Time                  `json:"collected_at"`
	Metrics     mcpSystemMetricsOutput     `json:"metrics"`
	Processes   []mcpProcessOutput         `json:"processes"`
	Containers  []mcpDockerContainerOutput `json:"containers"`
	Services    []mcpSystemdServiceOutput  `json:"services"`
	Warnings    []string                   `json:"warnings"`
}

type monitoringHistoryPoint struct {
	CollectedAt time.Time              `json:"collected_at"`
	Metrics     mcpSystemMetricsOutput `json:"metrics"`
}

func monitoringHistoryHours(hours int) (int, error) {
	if hours == 0 {
		return 24, nil
	}
	if hours < 1 || hours > 168 {
		return 0, fmt.Errorf("hours must be between 1 and 168")
	}
	return hours, nil
}

func (h *Handler) runMonitoringCommand(ctx context.Context, host terminal.HostConfig, command string, timeout time.Duration) (string, int, bool, error) {
	if !usesAgentChannel(host, CapabilitySystemMonitoring) {
		return h.sessions.RunCommand(ctx, host, command, timeout)
	}
	if h.db == nil {
		return "", -1, false, errors.New("database is unavailable")
	}
	var userID string
	if err := h.db.QueryRowContext(ctx, `SELECT user_id::text FROM hosts WHERE id=$1`, host.ID).Scan(&userID); err != nil {
		return "", -1, false, err
	}
	output, code, err := h.runAgentCommand(ctx, host.ID, userID, command, timeout)
	if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
		return h.sessions.RunCommand(ctx, host, command, timeout)
	}
	return output, code, false, err
}

func (h *Handler) collectHostMonitoring(ctx context.Context, host terminal.HostConfig) (monitoringSnapshot, error) {
	out := monitoringSnapshot{CollectedAt: time.Now().UTC(), Processes: []mcpProcessOutput{}, Containers: []mcpDockerContainerOutput{}, Services: []mcpSystemdServiceOutput{}, Warnings: []string{}}
	run := func(name, command string) (string, bool) {
		text, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 10*time.Second)
		if err != nil || code != 0 || truncated {
			if err != nil {
				out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v", name, err))
			} else {
				out.Warnings = append(out.Warnings, fmt.Sprintf("%s unavailable (exit %d)", name, code))
			}
			return "", false
		}
		return text, true
	}
	metricsCommand := `. /etc/os-release 2>/dev/null || true; printf 'hostname=%s\n' "$(hostname)"; printf 'os=%s\n' "${PRETTY_NAME:-Linux}"; printf 'kernel=%s\n' "$(uname -r)"; awk '{printf "uptime_seconds=%.0f\n", $1}' /proc/uptime; awk '{printf "load_1m=%s\nload_5m=%s\nload_15m=%s\n", $1, $2, $3}' /proc/loadavg; awk '/^MemTotal:/ {printf "memory_total_bytes=%.0f\n", $2*1024} /^MemAvailable:/ {printf "memory_available_bytes=%.0f\n", $2*1024}' /proc/meminfo; df -B1 --output=size,used,avail / | tail -n 1 | awk '{printf "disk_total_bytes=%s\ndisk_used_bytes=%s\ndisk_available_bytes=%s\n", $1, $2, $3}'`
	metricsRaw, ok := run("system metrics", metricsCommand)
	if !ok {
		return out, errors.New("could not collect required system metrics")
	}
	metrics, err := parseSystemMetrics(metricsRaw)
	if err != nil {
		return out, errors.New("could not parse system metrics")
	}
	out.Metrics = metrics
	if raw, ok := run("process list", "ps -eo pid,ppid,user,stat,pcpu,pmem,comm --sort=-pcpu --no-headers | head -n 20"); ok {
		if items, err := parseProcessList(raw); err == nil {
			out.Processes = items
		} else {
			out.Warnings = append(out.Warnings, "process list: invalid response")
		}
	}
	if raw, ok := run("Docker containers", "docker ps -a --format '{{.ID}}\t{{.Image}}\t{{.Names}}\t{{.Status}}\t{{.Ports}}'"); ok {
		if items, err := parseDockerContainers(raw); err == nil {
			out.Containers = items
		} else {
			out.Warnings = append(out.Warnings, "Docker containers: invalid response")
		}
	}
	if raw, ok := run("systemd services", "systemctl list-units --type=service --state=running,failed --no-legend --no-pager --plain --full | head -n 30"); ok {
		if items, err := parseSystemdServices(raw); err == nil {
			out.Services = items
		} else {
			out.Warnings = append(out.Warnings, "systemd services: invalid response")
		}
	}
	return out, nil
}

func (h *Handler) persistMonitoringSnapshot(ctx context.Context, userID, hostID string, snapshot monitoringSnapshot) error {
	metrics, err := json.Marshal(snapshot.Metrics)
	if err != nil {
		return err
	}
	processes, err := json.Marshal(snapshot.Processes)
	if err != nil {
		return err
	}
	containers, err := json.Marshal(snapshot.Containers)
	if err != nil {
		return err
	}
	services, err := json.Marshal(snapshot.Services)
	if err != nil {
		return err
	}
	warnings, err := json.Marshal(snapshot.Warnings)
	if err != nil {
		return err
	}
	_, err = h.db.ExecContext(ctx, `INSERT INTO host_monitoring_samples(user_id,host_id,collected_at,metrics,processes,containers,services,warnings) SELECT $1,$2,$3,$4::jsonb,$5::jsonb,$6::jsonb,$7::jsonb,$8::jsonb WHERE NOT EXISTS (SELECT 1 FROM host_monitoring_samples WHERE host_id=$2 AND collected_at > now() - interval '45 seconds')`, userID, hostID, snapshot.CollectedAt, metrics, processes, containers, services, warnings)
	if err != nil {
		return err
	}
	active := evaluateResourceAlerts(snapshot)
	activeKeys := make(map[string]bool, len(active))
	for _, alert := range active {
		activeKeys[alert.Key] = true
		_, err = h.db.ExecContext(ctx, `INSERT INTO resource_alert_events(user_id,host_id,alert_key,metric,severity,value,threshold,message,status,first_seen_at,last_seen_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'active',now(),now()) ON CONFLICT (host_id,alert_key) WHERE status='active' DO UPDATE SET metric=EXCLUDED.metric,severity=EXCLUDED.severity,value=EXCLUDED.value,threshold=EXCLUDED.threshold,message=EXCLUDED.message,last_seen_at=now()`, userID, hostID, alert.Key, alert.Metric, alert.Severity, alert.Value, alert.Threshold, alert.Message)
		if err != nil {
			return err
		}
	}
	for _, key := range []string{"memory", "disk", "load"} {
		if !activeKeys[key] {
			_, err = h.db.ExecContext(ctx, `UPDATE resource_alert_events SET status='resolved',resolved_at=now() WHERE host_id=$1 AND alert_key=$2 AND status='active'`, hostID, key)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Handler) hostMonitoring(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	out, err := h.collectHostMonitoring(r.Context(), host)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := h.persistMonitoringSnapshot(r.Context(), userID, r.PathValue("id"), out); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store monitoring sample")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) hostMonitoringHistory(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.ownedSSHHost(w, r); !ok {
		return
	}
	hours := 0
	if rawHours := r.URL.Query().Get("hours"); rawHours != "" {
		parsed, parseErr := strconv.Atoi(rawHours)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "hours must be an integer between 1 and 168")
			return
		}
		hours = parsed
	}
	hours, err := monitoringHistoryHours(hours)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT collected_at,metrics FROM host_monitoring_samples WHERE user_id=$1 AND host_id=$2 AND collected_at >= now() - ($3 * interval '1 hour') ORDER BY collected_at ASC LIMIT 1000`, userID, r.PathValue("id"), hours)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read monitoring history")
		return
	}
	defer rows.Close()
	out := make([]monitoringHistoryPoint, 0)
	for rows.Next() {
		var item monitoringHistoryPoint
		var raw []byte
		if err := rows.Scan(&item.CollectedAt, &raw); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read monitoring history")
			return
		}
		if err := json.Unmarshal(raw, &item.Metrics); err != nil {
			continue
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read monitoring history")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) monitoringCollectorLoop() {
	// Give the API and database time to become ready before the first sample.
	time.Sleep(10 * time.Second)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		h.collectAllHostMonitoring()
		<-ticker.C
	}
}

func (h *Handler) collectAllHostMonitoring() {
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	rows, err := h.db.QueryContext(ctx, `SELECT id::text,user_id::text FROM hosts ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return
	}
	type target struct{ hostID, userID string }
	targets := make([]target, 0)
	for rows.Next() {
		var item target
		if rows.Scan(&item.hostID, &item.userID) == nil {
			targets = append(targets, item)
		}
	}
	rows.Close()
	workers := 3
	semaphore := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, item := range targets {
		select {
		case <-ctx.Done():
			break
		case semaphore <- struct{}{}:
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(item target) {
			defer wg.Done()
			defer func() { <-semaphore }()
			host, err := loadOwnedHostConfig(ctx, h.db, h.encryptionKey, item.userID, item.hostID)
			if err != nil {
				return
			}
			snapshot, err := h.collectHostMonitoring(ctx, host)
			if err != nil {
				return
			}
			_ = h.persistMonitoringSnapshot(ctx, item.userID, item.hostID, snapshot)
		}(item)
	}
	wg.Wait()
	_, _ = h.db.ExecContext(context.Background(), `DELETE FROM host_monitoring_samples WHERE collected_at < now() - interval '30 days'`)
	_, _ = h.db.ExecContext(context.Background(), `DELETE FROM remote_jobs WHERE started_at < now() - interval '90 days'`)
}
