package httpapi

import (
	"os"
	"strings"
	"testing"
)

func TestMonitoringHistoryHoursAreBounded(t *testing.T) {
	cases := []struct {
		name        string
		input, want int
		wantErr     bool
	}{
		{"default", 0, 24, false},
		{"minimum", 1, 1, false},
		{"maximum", 168, 168, false},
		{"negative", -1, 0, true},
		{"too large", 169, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := monitoringHistoryHours(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v wantErr=%t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
	}
}

func TestBoundJobTextKeepsRecentOutputWithinLimit(t *testing.T) {
	input := string(make([]byte, maxJobOutputBytes+100)) + "tail"
	got := boundJobText(input, maxJobOutputBytes)
	if len(got) > maxJobOutputBytes {
		t.Fatalf("output length %d exceeds limit", len(got))
	}
	if got[len(got)-4:] != "tail" {
		t.Fatal("expected most recent output to be preserved")
	}
}

func TestDashboardPersistenceMigrationCreatesOwnedHistoryAndJobTables(t *testing.T) {
	migration, err := os.ReadFile("../../migrations/015_monitoring_history_and_jobs.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(migration)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS host_monitoring_samples",
		"REFERENCES hosts(id) ON DELETE CASCADE",
		"CREATE INDEX IF NOT EXISTS host_monitoring_samples_host_time_idx",
		"CREATE TABLE IF NOT EXISTS remote_jobs",
		"REFERENCES mcp_tokens(id) ON DELETE SET NULL",
		"CREATE INDEX IF NOT EXISTS remote_jobs_user_started_idx",
		"status = 'interrupted'",
		"interval '30 days'",
		"interval '90 days'",
	} {
		if !strings.Contains(sql, required) {
			t.Errorf("migration missing %q", required)
		}
	}
}
