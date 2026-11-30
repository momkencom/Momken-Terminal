package composepreview

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Finding struct {
	Severity  string
	Code      string
	Preview   string
	Component string
	Message   string
	Source    string
}
type AuditResult struct {
	Project      string
	PreviewCount int
	Errors       int
	Warnings     int
	Findings     []Finding
}

func number(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}
func object(v any) map[string]any { m, _ := v.(map[string]any); return m }
func textValue(v any) string      { s, _ := v.(string); return strings.TrimSpace(s) }

func AuditTree(preview string, raw []byte) AuditResult {
	result := AuditResult{}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		result.Errors++
		result.Findings = append(result.Findings, Finding{Severity: "error", Code: "invalid_component_tree", Preview: preview, Message: "Component tree is not valid JSON"})
		return result
	}
	width, height := number(root["width"]), number(root["height"])
	density := number(root["densityDpi"]) / 160
	if density <= 0 {
		density = 1
	}
	var visit func(any, bool, bool)
	visit = func(node any, verticalScroll, horizontalScroll bool) {
		m := object(node)
		if m == nil {
			return
		}
		name := textValue(m["name"])
		bounds := object(m["bounds"])
		sem := object(m["semantics"])
		mods := object(m["modifiers"])
		if textValue(mods["scroll"]) == "true" {
			if name == "Row" {
				horizontalScroll = true
			} else if name == "Column" || name == "LazyColumn" {
				verticalScroll = true
			}
		}
		if bounds != nil && width > 0 && height > 0 {
			left, top, right, bottom := number(bounds["left"]), number(bounds["top"]), number(bounds["right"]), number(bounds["bottom"])
			if !horizontalScroll && (left < 0 || right > width) {
				result.Errors++
				result.Findings = append(result.Findings, Finding{Severity: "error", Code: "viewport_overflow", Preview: preview, Component: name, Message: fmt.Sprintf("Horizontal bounds (%.0f, %.0f)-(%.0f, %.0f) exceed preview width %.0f", left, top, right, bottom, width), Source: sourceOf(m)})
			}
			clickable := false
			for k, v := range mods {
				if (k == "clickable" || k == "pointerInput") && v != nil && v != false && !strings.Contains(strings.ToLower(fmt.Sprint(v)), "enabled=false") {
					clickable = true
				}
			}
			for k, v := range sem {
				if k == "actions" && textValue(v) != "" {
					clickable = true
				}
			}
			if clickable {
				w, h := number(bounds["width"])/density, number(bounds["height"])/density
				if w < 48 || h < 48 {
					result.Warnings++
					result.Findings = append(result.Findings, Finding{Severity: "warning", Code: "small_touch_target", Preview: preview, Component: name, Message: fmt.Sprintf("Interactive target is %.0fx%.0f dp; recommended minimum is 48x48 dp", w, h), Source: sourceOf(m)})
				}
				label := textValue(sem["contentDescription"])
				if label == "" {
					label = textValue(sem["text"])
				}
				if label == "" {
					result.Warnings++
					result.Findings = append(result.Findings, Finding{Severity: "warning", Code: "missing_accessibility_label", Preview: preview, Component: name, Message: "Interactive element has no text or contentDescription semantics", Source: sourceOf(m)})
				}
			}
		}
		if children, ok := m["children"].([]any); ok {
			for _, child := range children {
				visit(child, verticalScroll, horizontalScroll)
			}
		}
	}
	if components, ok := root["components"].([]any); ok {
		for _, component := range components {
			visit(component, false, false)
		}
	}
	return result
}
func sourceOf(m map[string]any) string {
	loc := object(m["sourceLocation"])
	if loc == nil {
		return ""
	}
	file := textValue(loc["fileName"])
	line := number(loc["lineNumber"])
	if file == "" {
		return ""
	}
	if line > 0 {
		return fmt.Sprintf("%s:%d", file, int(line))
	}
	return file
}

func (s *Service) Audit(name string) (AuditResult, error) {
	p, err := s.project(name)
	if err != nil {
		return AuditResult{}, err
	}
	result := AuditResult{Project: name}
	err = filepath.WalkDir(p.OutputDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		part := AuditTree(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), raw)
		result.PreviewCount++
		result.Errors += part.Errors
		result.Warnings += part.Warnings
		result.Findings = append(result.Findings, part.Findings...)
		return nil
	})
	if err != nil {
		return AuditResult{}, err
	}
	if result.PreviewCount == 0 {
		return AuditResult{}, fmt.Errorf("no component-tree JSON files found; render previews first")
	}
	return result, nil
}
