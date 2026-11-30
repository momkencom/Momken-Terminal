package httpapi

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type mcpSystemMetricsOutput struct {
	Hostname             string  `json:"hostname"`
	OS                   string  `json:"os"`
	Kernel               string  `json:"kernel"`
	UptimeSeconds        uint64  `json:"uptime_seconds"`
	Load1                float64 `json:"load_1m"`
	Load5                float64 `json:"load_5m"`
	Load15               float64 `json:"load_15m"`
	MemoryTotalBytes     uint64  `json:"memory_total_bytes"`
	MemoryAvailableBytes uint64  `json:"memory_available_bytes"`
	DiskTotalBytes       uint64  `json:"disk_total_bytes"`
	DiskUsedBytes        uint64  `json:"disk_used_bytes"`
	DiskAvailableBytes   uint64  `json:"disk_available_bytes"`
}

func parseSystemMetrics(raw string) (mcpSystemMetricsOutput, error) {
	values := make(map[string]string, 12)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return mcpSystemMetricsOutput{}, fmt.Errorf("invalid system metrics line")
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if _, exists := values[key]; exists {
			return mcpSystemMetricsOutput{}, fmt.Errorf("duplicate system metrics field %q", key)
		}
		values[key] = value
	}
	text := func(key string) (string, error) {
		value := values[key]
		if value == "" {
			return "", fmt.Errorf("missing system metrics field %q", key)
		}
		return value, nil
	}
	integer := func(key string) (uint64, error) {
		value, err := text(key)
		if err != nil {
			return 0, err
		}
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid system metrics field %q", key)
		}
		return parsed, nil
	}
	decimal := func(key string) (float64, error) {
		value, err := text(key)
		if err != nil {
			return 0, err
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
			return 0, fmt.Errorf("invalid system metrics field %q", key)
		}
		return parsed, nil
	}
	var out mcpSystemMetricsOutput
	var err error
	if out.Hostname, err = text("hostname"); err != nil {
		return out, err
	}
	if out.OS, err = text("os"); err != nil {
		return out, err
	}
	if out.Kernel, err = text("kernel"); err != nil {
		return out, err
	}
	if out.UptimeSeconds, err = integer("uptime_seconds"); err != nil {
		return out, err
	}
	if out.Load1, err = decimal("load_1m"); err != nil {
		return out, err
	}
	if out.Load5, err = decimal("load_5m"); err != nil {
		return out, err
	}
	if out.Load15, err = decimal("load_15m"); err != nil {
		return out, err
	}
	if out.MemoryTotalBytes, err = integer("memory_total_bytes"); err != nil {
		return out, err
	}
	if out.MemoryAvailableBytes, err = integer("memory_available_bytes"); err != nil {
		return out, err
	}
	if out.DiskTotalBytes, err = integer("disk_total_bytes"); err != nil {
		return out, err
	}
	if out.DiskUsedBytes, err = integer("disk_used_bytes"); err != nil {
		return out, err
	}
	if out.DiskAvailableBytes, err = integer("disk_available_bytes"); err != nil {
		return out, err
	}
	if out.MemoryAvailableBytes > out.MemoryTotalBytes || out.DiskUsedBytes > out.DiskTotalBytes || out.DiskAvailableBytes > out.DiskTotalBytes-out.DiskUsedBytes {
		return mcpSystemMetricsOutput{}, fmt.Errorf("inconsistent system metrics totals")
	}
	return out, nil
}
