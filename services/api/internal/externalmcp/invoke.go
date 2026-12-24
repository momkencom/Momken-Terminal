package externalmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/safehttp"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	MaxToolArgumentsBytes = 128 << 10
	MaxToolResultBytes    = 1 << 20
	ToolCallTimeout       = 15 * time.Second
)

// ValidateToolArguments validates a JSON object against the exact schema saved
// during discovery. Remote references are intentionally not loaded: schemas
// must be self-contained and cannot cause secondary network requests.
func ValidateToolArguments(schemaJSON json.RawMessage, arguments map[string]any) error {
	if len(schemaJSON) == 0 || len(schemaJSON) > MaxToolSchemaBytes {
		return errors.New("external MCP tool schema is missing or exceeds the size limit")
	}
	if arguments == nil {
		arguments = map[string]any{}
	}
	encoded, err := json.Marshal(arguments)
	if err != nil || len(encoded) > MaxToolArgumentsBytes {
		return errors.New("external MCP tool arguments are invalid or exceed the size limit")
	}

	var schema jsonschema.Schema
	if err := json.Unmarshal(schemaJSON, &schema); err != nil {
		return fmt.Errorf("decode external MCP tool schema: %w", err)
	}
	resolved, err := schema.Resolve(&jsonschema.ResolveOptions{})
	if err != nil {
		return fmt.Errorf("resolve external MCP tool schema: %w", err)
	}
	if err := resolved.Validate(arguments); err != nil {
		return fmt.Errorf("external MCP tool arguments do not match the discovered schema: %w", err)
	}
	return nil
}

// InvokeTool performs one bounded remote tool call. Callers must enforce
// integration ownership, connected state and the enabled-tool allowlist before
// reaching this transport boundary.
func InvokeTool(ctx context.Context, endpoint, toolName string, schemaJSON json.RawMessage, arguments map[string]any, resolver safehttp.Resolver) (*mcp.CallToolResult, error) {
	if toolName == "" || len(toolName) > 128 {
		return nil, errors.New("external MCP tool name is invalid")
	}
	if err := ValidateToolArguments(schemaJSON, arguments); err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, ToolCallTimeout)
	defer cancel()

	transport, err := NewStreamableTransport(callCtx, endpoint, resolver)
	if err != nil {
		return nil, fmt.Errorf("prepare external MCP transport: %w", err)
	}
	session, err := NewMCPClient().Connect(callCtx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("initialize external MCP session: %w", err)
	}
	defer session.Close()

	result, err := session.CallTool(callCtx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: arguments,
	})
	if err != nil {
		return nil, fmt.Errorf("call external MCP tool: %w", err)
	}
	if result == nil {
		return nil, errors.New("external MCP server returned an empty tool result")
	}
	encoded, err := json.Marshal(result)
	if err != nil || len(encoded) > MaxToolResultBytes {
		return nil, errors.New("external MCP tool result is invalid or exceeds the size limit")
	}
	return result, nil
}
