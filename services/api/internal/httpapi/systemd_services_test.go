package httpapi

import "testing"

func TestParseSystemdServicesParsesRunningAndFailedUnits(t *testing.T) {
	input := "momken-terminal-api.service loaded active running Momken Terminal API\nmomken-worker.service loaded failed failed Background Worker\n"
	got, err := parseSystemdServices(input)
	if err != nil {
		t.Fatalf("parseSystemdServices() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d services, want 2", len(got))
	}
	if got[0].Unit != "momken-terminal-api.service" || got[0].Active != "active" || got[0].Sub != "running" || got[0].Description != "Momken Terminal API" {
		t.Fatalf("unexpected service: %+v", got[0])
	}
	if got[1].Active != "failed" {
		t.Fatalf("expected failed unit, got %+v", got[1])
	}
}

func TestParseSystemdServicesRejectsMalformedRows(t *testing.T) {
	if _, err := parseSystemdServices("service.service loaded active\n"); err == nil {
		t.Fatal("expected malformed row to fail")
	}
}
