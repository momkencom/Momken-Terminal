package httpapi

import (
	"os"
	"testing"
)

func TestEvaluateResourceAlertsUsesRealSnapshotAndConfiguredThresholds(t *testing.T) {
	t.Setenv("MONITORING_MEMORY_ALERT_PERCENT", "80")
	t.Setenv("MONITORING_DISK_ALERT_PERCENT", "90")
	t.Setenv("MONITORING_LOAD_ALERT_THRESHOLD", "3.5")
	snapshot := monitoringSnapshot{Metrics: mcpSystemMetricsOutput{
		MemoryTotalBytes: 1000, MemoryAvailableBytes: 150,
		DiskTotalBytes: 1000, DiskUsedBytes: 910,
		Load1: 3.7,
	}}
	alerts := evaluateResourceAlerts(snapshot)
	if len(alerts) != 3 {
		t.Fatalf("got %d alerts, want 3: %#v", len(alerts), alerts)
	}
	if alerts[0].Key != "memory" || alerts[1].Key != "disk" || alerts[2].Key != "load" {
		t.Fatalf("unexpected alert keys: %#v", alerts)
	}
	if alerts[0].Value != 85 || alerts[1].Value != 91 {
		t.Fatalf("unexpected measured values: %#v", alerts)
	}
}

func TestEvaluateResourceAlertsDoesNotAlertBelowThresholdOrWithZeroCapacity(t *testing.T) {
	_ = os.Unsetenv("MONITORING_MEMORY_ALERT_PERCENT")
	snapshot := monitoringSnapshot{Metrics: mcpSystemMetricsOutput{MemoryTotalBytes: 0, DiskTotalBytes: 0, Load1: 0}}
	if alerts := evaluateResourceAlerts(snapshot); len(alerts) != 0 {
		t.Fatalf("unexpected alerts: %#v", alerts)
	}
}
