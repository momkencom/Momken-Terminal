package externalmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/safehttp"
)

const MaxDiscoveredTools = 256
const MaxToolSchemaBytes = 128 << 10

type DiscoveredTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// normalizeDiscoveredTool validates untrusted metadata before it is persisted.
func normalizeDiscoveredTool(name, description string, inputSchema any) (DiscoveredTool, error) {
	if strings.TrimSpace(name) == "" || len(name) > 128 || !utf8.ValidString(name) {
		return DiscoveredTool{}, errors.New("external MCP server returned an invalid tool name")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return DiscoveredTool{}, errors.New("external MCP server returned an invalid tool name")
		}
	}
	schema, err := json.Marshal(inputSchema)
	if err != nil || len(schema) == 0 || len(schema) > MaxToolSchemaBytes {
		return DiscoveredTool{}, errors.New("external MCP server returned an invalid or oversized tool schema")
	}
	var schemaObject map[string]json.RawMessage
	if err := json.Unmarshal(schema, &schemaObject); err != nil || schemaObject == nil {
		return DiscoveredTool{}, errors.New("external MCP server returned a non-object tool schema")
	}
	if !utf8.ValidString(description) {
		description = strings.ToValidUTF8(description, "�")
	}
	if len(description) > 4096 {
		description = description[:4096]
		for !utf8.ValidString(description) {
			description = description[:len(description)-1]
		}
	}
	return DiscoveredTool{Name: name, Description: description, InputSchema: schema}, nil
}

// DiscoverTools performs a bounded MCP handshake and tools/list request. It
// never invokes remote tools and closes the session before returning.
func DiscoverTools(ctx context.Context, endpoint string, resolver safehttp.Resolver) ([]DiscoveredTool, error) {
	transport, err := NewStreamableTransport(ctx, endpoint, resolver)
	if err != nil {
		return nil, err
	}
	session, err := NewMCPClient().Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("initialize external MCP session: %w", err)
	}
	defer session.Close()

	result, err := session.ListTools(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("list external MCP tools: %w", err)
	}
	if result == nil || len(result.Tools) > MaxDiscoveredTools {
		return nil, errors.New("external MCP server returned an invalid tool count")
	}

	tools := make([]DiscoveredTool, 0, len(result.Tools))
	seen := make(map[string]struct{}, len(result.Tools))
	for _, tool := range result.Tools {
		if tool == nil {
			return nil, errors.New("external MCP server returned an invalid tool definition")
		}
		if _, exists := seen[tool.Name]; exists {
			return nil, errors.New("external MCP server returned duplicate tool names")
		}
		normalized, err := normalizeDiscoveredTool(tool.Name, tool.Description, tool.InputSchema)
		if err != nil {
			return nil, err
		}
		seen[tool.Name] = struct{}{}
		tools = append(tools, normalized)
	}
	return tools, nil
}
