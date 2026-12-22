package externalmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/safehttp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const MaxDiscoveredTools = 256
const MaxToolSchemaBytes = 128 << 10

type DiscoveredTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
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
		if tool == nil || tool.Name == "" || len(tool.Name) > 128 {
			return nil, errors.New("external MCP server returned an invalid tool definition")
		}
		if _, exists := seen[tool.Name]; exists {
			return nil, errors.New("external MCP server returned duplicate tool names")
		}
		seen[tool.Name] = struct{}{}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil || len(schema) > MaxToolSchemaBytes {
			return nil, errors.New("external MCP server returned an invalid or oversized tool schema")
		}
		description := tool.Description
		if len(description) > 4096 {
			description = description[:4096]
		}
		tools = append(tools, DiscoveredTool{
			Name: tool.Name, Description: description, InputSchema: schema,
		})
	}
	return tools, nil
}
