package externalmcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateToolArguments(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","minLength":1}},"required":["query"],"additionalProperties":false}`)

	t.Run("accepts valid arguments", func(t *testing.T) {
		if err := ValidateToolArguments(schema, map[string]any{"query": "hello"}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("rejects missing required property", func(t *testing.T) {
		if err := ValidateToolArguments(schema, map[string]any{}); err == nil {
			t.Fatal("expected required property validation error")
		}
	})
	t.Run("rejects unexpected property", func(t *testing.T) {
		if err := ValidateToolArguments(schema, map[string]any{"query": "hello", "admin": true}); err == nil {
			t.Fatal("expected additional property validation error")
		}
	})
	t.Run("rejects non-self-contained schema", func(t *testing.T) {
		remote := json.RawMessage(`{"$ref":"https://example.com/schema.json"}`)
		if err := ValidateToolArguments(remote, map[string]any{}); err == nil {
			t.Fatal("expected remote schema reference to be rejected")
		}
	})
	t.Run("rejects oversized arguments", func(t *testing.T) {
		if err := ValidateToolArguments(schema, map[string]any{"query": strings.Repeat("x", MaxToolArgumentsBytes)}); err == nil {
			t.Fatal("expected oversized arguments to be rejected")
		}
	})
	t.Run("rejects oversized schema", func(t *testing.T) {
		large := json.RawMessage(`{"description":"` + strings.Repeat("x", MaxToolSchemaBytes) + `"}`)
		if err := ValidateToolArguments(large, map[string]any{}); err == nil {
			t.Fatal("expected oversized schema to be rejected")
		}
	})
}
