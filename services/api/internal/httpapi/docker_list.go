package httpapi

import (
	"fmt"
	"strings"
)

type mcpDockerContainerOutput struct {
	ID     string `json:"id"`
	Image  string `json:"image"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Ports  string `json:"ports"`
}

func parseDockerContainers(raw string) ([]mcpDockerContainerOutput, error) {
	lines := strings.Split(raw, "\n")
	containers := make([]mcpDockerContainerOutput, 0, len(lines))
	for lineNumber, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "ID\t") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			return nil, fmt.Errorf("invalid Docker container row %d", lineNumber+1)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		if fields[0] == "" || fields[1] == "" || fields[2] == "" || fields[3] == "" {
			return nil, fmt.Errorf("missing Docker container field on row %d", lineNumber+1)
		}
		containers = append(containers, mcpDockerContainerOutput{ID: fields[0], Image: fields[1], Name: fields[2], Status: fields[3], Ports: fields[4]})
		if len(containers) > 30 {
			return nil, fmt.Errorf("Docker container list exceeds maximum row count")
		}
	}
	return containers, nil
}
