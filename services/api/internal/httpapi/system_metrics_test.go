package httpapi

import "testing"

func TestParseSystemMetricsParsesLinuxHostMetrics(t *testing.T) {
	input := "hostname=vmi3750205\nos=Ubuntu 24.04.5 LTS\nkernel=6.8.0-151-generic\nuptime_seconds=12345\nload_1m=0.25\nload_5m=0.50\nload_15m=0.75\nmemory_total_bytes=16000000000\nmemory_available_bytes=8000000000\ndisk_total_bytes=200000000000\ndisk_used_bytes=80000000000\ndisk_available_bytes=120000000000\n"
	got, err := parseSystemMetrics(input)
	if err != nil {
		t.Fatalf("parseSystemMetrics() error = %v", err)
	}
	if got.Hostname != "vmi3750205" || got.OS != "Ubuntu 24.04.5 LTS" || got.Kernel != "6.8.0-151-generic" {
		t.Fatalf("unexpected host identity: %+v", got)
	}
	if got.UptimeSeconds != 12345 || got.Load1 != 0.25 || got.Load5 != 0.5 || got.Load15 != 0.75 {
		t.Fatalf("unexpected uptime/load metrics: %+v", got)
	}
	if got.MemoryTotalBytes != 16000000000 || got.MemoryAvailableBytes != 8000000000 {
		t.Fatalf("unexpected memory metrics: %+v", got)
	}
	if got.DiskTotalBytes != 200000000000 || got.DiskUsedBytes != 80000000000 || got.DiskAvailableBytes != 120000000000 {
		t.Fatalf("unexpected disk metrics: %+v", got)
	}
}

func TestParseSystemMetricsRejectsMissingOrInvalidFields(t *testing.T) {
	if _, err := parseSystemMetrics("hostname=host\n"); err == nil {
		t.Fatal("expected missing fields to be rejected")
	}
	input := "hostname=h\nos=Linux\nkernel=k\nuptime_seconds=bad\nload_1m=0\nload_5m=0\nload_15m=0\nmemory_total_bytes=1\nmemory_available_bytes=1\ndisk_total_bytes=1\ndisk_used_bytes=0\ndisk_available_bytes=1\n"
	if _, err := parseSystemMetrics(input); err == nil {
		t.Fatal("expected invalid numeric field to be rejected")
	}
}
