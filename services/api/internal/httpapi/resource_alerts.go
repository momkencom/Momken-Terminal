package httpapi

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"
)

type resourceAlert struct {
	Key       string  `json:"key"`
	Metric    string  `json:"metric"`
	Severity  string  `json:"severity"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Message   string  `json:"message"`
}

func alertThreshold(name string, fallback float64) float64 {
	value, err := strconv.ParseFloat(os.Getenv(name), 64)
	if err != nil || value <= 0 || value > 100 {
		return fallback
	}
	return value
}

func evaluateResourceAlerts(snapshot monitoringSnapshot) []resourceAlert {
	alerts := make([]resourceAlert, 0, 3)
	metrics := snapshot.Metrics
	memoryThreshold := alertThreshold("MONITORING_MEMORY_ALERT_PERCENT", 85)
	diskThreshold := alertThreshold("MONITORING_DISK_ALERT_PERCENT", 85)
	loadThreshold := alertThreshold("MONITORING_LOAD_ALERT_THRESHOLD", 4)
	if metrics.MemoryTotalBytes > 0 {
		used := float64(metrics.MemoryTotalBytes-metrics.MemoryAvailableBytes) / float64(metrics.MemoryTotalBytes) * 100
		if used >= memoryThreshold {
			alerts = append(alerts, resourceAlert{Key: "memory", Metric: "memory", Severity: "warning", Value: used, Threshold: memoryThreshold, Message: fmt.Sprintf("Memory usage %.1f%% reached the %.1f%% threshold", used, memoryThreshold)})
		}
	}
	if metrics.DiskTotalBytes > 0 {
		used := float64(metrics.DiskUsedBytes) / float64(metrics.DiskTotalBytes) * 100
		if used >= diskThreshold {
			alerts = append(alerts, resourceAlert{Key: "disk", Metric: "disk", Severity: "warning", Value: used, Threshold: diskThreshold, Message: fmt.Sprintf("Disk usage %.1f%% reached the %.1f%% threshold", used, diskThreshold)})
		}
	}
	if metrics.Load1 >= loadThreshold {
		alerts = append(alerts, resourceAlert{Key: "load", Metric: "load_1m", Severity: "warning", Value: metrics.Load1, Threshold: loadThreshold, Message: fmt.Sprintf("1-minute load %.2f reached the %.2f threshold", metrics.Load1, loadThreshold)})
	}
	return alerts
}

func (h *Handler) hostResourceAlerts(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.ownedSSHHost(w, r); !ok {
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id,alert_key,metric,severity,value,threshold,message,status,first_seen_at,last_seen_at,resolved_at FROM resource_alert_events WHERE user_id=$1 AND host_id=$2 ORDER BY last_seen_at DESC LIMIT 100`, userID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read resource alerts")
		return
	}
	defer rows.Close()
	type alertRecord struct {
		ID          int64      `json:"id"`
		Key         string     `json:"key"`
		Metric      string     `json:"metric"`
		Severity    string     `json:"severity"`
		Value       float64    `json:"value"`
		Threshold   float64    `json:"threshold"`
		Message     string     `json:"message"`
		Status      string     `json:"status"`
		FirstSeenAt time.Time  `json:"first_seen_at"`
		LastSeenAt  time.Time  `json:"last_seen_at"`
		ResolvedAt  *time.Time `json:"resolved_at"`
	}
	out := make([]alertRecord, 0)
	for rows.Next() {
		var item alertRecord
		if err := rows.Scan(&item.ID, &item.Key, &item.Metric, &item.Severity, &item.Value, &item.Threshold, &item.Message, &item.Status, &item.FirstSeenAt, &item.LastSeenAt, &item.ResolvedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read resource alerts")
			return
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read resource alerts")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
