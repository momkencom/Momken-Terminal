package httpapi

import (
	"strings"
	"testing"
)

func TestFormatSSEMessage(t *testing.T) {
	got := formatSSEMessage("dashboard.update", []byte(`{"jobs":[]}`))
	if !strings.Contains(got, "event: dashboard.update\n") {
		t.Fatalf("missing event name: %q", got)
	}
	if !strings.Contains(got, "data: {\"jobs\":[]}\n\n") {
		t.Fatalf("missing JSON data frame: %q", got)
	}
}

func TestFormatSSEMessageRejectsMultilineEventNames(t *testing.T) {
	got := formatSSEMessage("dashboard.update\ninjected", []byte(`{}`))
	if strings.Contains(got, "event: injected") {
		t.Fatalf("event name injection was not sanitized: %q", got)
	}
}
