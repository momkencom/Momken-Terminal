package composepreview

import (
	"encoding/json"
	"testing"
)

func TestAuditFindsOverflowAndSmallUnnamedTouchTargets(t *testing.T) {
	tree := map[string]any{
		"width": 400, "height": 800, "densityDpi": 160,
		"components": []any{map[string]any{"name": "Root", "bounds": map[string]any{"left": 0, "top": 0, "right": 400, "bottom": 800, "width": 400, "height": 800}, "children": []any{
			map[string]any{"name": "Button", "bounds": map[string]any{"left": 380, "top": 20, "right": 420, "bottom": 60, "width": 40, "height": 40}, "modifiers": map[string]any{"clickable": "enabled=true"}},
		}}},
	}
	raw, _ := json.Marshal(tree)
	got := AuditTree("HomePreview", raw)
	if got.Errors != 1 || got.Warnings < 1 {
		t.Fatalf("expected overflow error and touch-target warning, got %#v", got)
	}
}

func TestAuditAcceptsNamedAdequateControlInsideViewport(t *testing.T) {
	tree := map[string]any{
		"width": 400, "height": 800, "densityDpi": 160,
		"components": []any{map[string]any{"name": "Button", "bounds": map[string]any{"left": 20, "top": 20, "right": 100, "bottom": 80, "width": 80, "height": 60}, "semantics": map[string]any{"role": "Button", "contentDescription": "Save", "actions": "OnClick"}, "modifiers": map[string]any{"clickable": "enabled=true"}}},
	}
	raw, _ := json.Marshal(tree)
	got := AuditTree("SavePreview", raw)
	if got.Errors != 0 || got.Warnings != 0 {
		t.Fatalf("expected clean audit, got %#v", got)
	}
}

func TestAuditDoesNotFlagExpectedScrollableContentOverflow(t *testing.T) {
	tree := map[string]any{
		"width": 400, "height": 800, "densityDpi": 160,
		"components": []any{map[string]any{"name": "Column", "modifiers": map[string]any{"scroll": "true"}, "bounds": map[string]any{"left": 0, "top": 0, "right": 400, "bottom": 1200, "width": 400, "height": 1200}, "children": []any{
			map[string]any{"name": "Text", "bounds": map[string]any{"left": 10, "top": 900, "right": 390, "bottom": 950, "width": 380, "height": 50}},
		}}},
	}
	raw, _ := json.Marshal(tree)
	got := AuditTree("ScrollablePreview", raw)
	if got.Errors != 0 {
		t.Fatalf("scrollable content should not be reported as horizontal overflow: %#v", got)
	}
}
