package externalmcp

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizeDiscoveredTool(t *testing.T) {
	t.Run("accepts object schema", func(t *testing.T) {
		got, err := normalizeDiscoveredTool("lookup", "Find a record", map[string]any{
			"type":       "object",
			"properties": map[string]any{"id": map[string]any{"type": "string"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(got.InputSchema, &schema); err != nil {
			t.Fatalf("schema is not valid JSON: %v", err)
		}
		if schema["type"] != "object" {
			t.Fatalf("schema type = %v, want object", schema["type"])
		}
	})

	t.Run("rejects blank name", func(t *testing.T) {
		if _, err := normalizeDiscoveredTool("  ", "", map[string]any{}); err == nil {
			t.Fatal("expected blank tool name to be rejected")
		}
	})

	t.Run("rejects control characters in name", func(t *testing.T) {
		if _, err := normalizeDiscoveredTool("lookup\nadmin", "", map[string]any{}); err == nil {
			t.Fatal("expected control character in tool name to be rejected")
		}
	})

	t.Run("rejects non-object schema", func(t *testing.T) {
		if _, err := normalizeDiscoveredTool("lookup", "", []string{"not", "an", "object"}); err == nil {
			t.Fatal("expected non-object schema to be rejected")
		}
	})

	t.Run("rejects null schema", func(t *testing.T) {
		if _, err := normalizeDiscoveredTool("lookup", "", nil); err == nil {
			t.Fatal("expected null schema to be rejected")
		}
	})

	t.Run("rejects oversized schema", func(t *testing.T) {
		large := map[string]any{"description": strings.Repeat("x", MaxToolSchemaBytes)}
		if _, err := normalizeDiscoveredTool("lookup", "", large); err == nil {
			t.Fatal("expected oversized schema to be rejected")
		}
	})

	t.Run("description limit preserves UTF-8", func(t *testing.T) {
		got, err := normalizeDiscoveredTool("lookup", strings.Repeat("界", 2000), map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Description) > 4096 || !utf8.ValidString(got.Description) {
			t.Fatalf("description is not valid bounded UTF-8 (bytes=%d)", len(got.Description))
		}
	})
}
