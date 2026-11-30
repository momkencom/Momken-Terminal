package httpapi

import (
	"fmt"
	"strings"
)

type mcpSystemdServiceOutput struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

func parseSystemdServices(raw string) ([]mcpSystemdServiceOutput, error) {
	lines := strings.Split(raw, "\n")
	services := make([]mcpSystemdServiceOutput, 0, len(lines))
	for lineNumber, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 5 {
			return nil, fmt.Errorf("invalid systemd service row %d", lineNumber+1)
		}
		services = append(services, mcpSystemdServiceOutput{Unit: fields[0], Load: fields[1], Active: fields[2], Sub: fields[3], Description: strings.Join(fields[4:], " ")})
		if len(services) > 30 {
			return nil, fmt.Errorf("systemd service list exceeds maximum row count")
		}
	}
	return services, nil
}
