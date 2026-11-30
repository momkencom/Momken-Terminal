package httpapi

import (
	"fmt"
	"strconv"
	"strings"
)

type mcpProcessOutput struct {
	PID           int     `json:"pid"`
	PPID          int     `json:"ppid"`
	User          string  `json:"user"`
	State         string  `json:"state"`
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryPercent float64 `json:"memory_percent"`
	Command       string  `json:"command"`
}

func parseProcessList(raw string) ([]mcpProcessOutput, error) {
	lines := strings.Split(raw, "\n")
	processes := make([]mcpProcessOutput, 0, len(lines))
	for lineNumber, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if strings.EqualFold(fields[0], "PID") {
			continue
		}
		if len(fields) < 7 {
			return nil, fmt.Errorf("invalid process row %d", lineNumber+1)
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 {
			return nil, fmt.Errorf("invalid process PID on row %d", lineNumber+1)
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil || ppid < 0 {
			return nil, fmt.Errorf("invalid process PPID on row %d", lineNumber+1)
		}
		cpu, err := strconv.ParseFloat(fields[4], 64)
		if err != nil || cpu < 0 {
			return nil, fmt.Errorf("invalid process CPU on row %d", lineNumber+1)
		}
		memory, err := strconv.ParseFloat(fields[5], 64)
		if err != nil || memory < 0 {
			return nil, fmt.Errorf("invalid process memory on row %d", lineNumber+1)
		}
		processes = append(processes, mcpProcessOutput{PID: pid, PPID: ppid, User: fields[2], State: fields[3], CPUPercent: cpu, MemoryPercent: memory, Command: strings.Join(fields[6:], " ")})
		if len(processes) > 20 {
			return nil, fmt.Errorf("process list exceeds maximum row count")
		}
	}
	return processes, nil
}
