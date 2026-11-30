//go:build integration

package composepreview

import (
	"context"
	"os"
	"testing"
)

func TestMomkenHealthAndroidCLIIntegration(t *testing.T) {
	root := "/home/barakanid/momken_projects/momken-health/android"
	cli := "/home/barakanid/.local/bin/android"
	if _, err := os.Stat(root); err != nil {
		t.Skip("Momken Health project is not present")
	}
	if _, err := os.Stat(cli); err != nil {
		t.Skip("Android CLI is not installed")
	}
	service := New(map[string]Project{"momken-health": {Root: root, Target: ":app"}}, cli)
	list, err := service.List(context.Background(), "momken-health")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Previews) < 4 {
		t.Fatalf("expected at least four Compose previews, got %d", len(list.Previews))
	}
	rendered, err := service.Render(context.Background(), "momken-health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rendered.Images) != len(list.Previews) {
		t.Fatalf("expected %d rendered images, got %d", len(list.Previews), len(rendered.Images))
	}
}

func TestMomkenHealthAuditRenderedArtifacts(t *testing.T) {
	root := "/home/barakanid/momken_projects/momken-health/android"
	s := New(map[string]Project{"momken-health": {Root: root, Target: ":app"}}, "/home/barakanid/.local/bin/android")
	report, err := s.Audit("momken-health")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, f := range report.Findings {
		counts[f.Code]++
	}
	t.Logf("Momken Health audit: previews=%d errors=%d warnings=%d breakdown=%v", report.PreviewCount, report.Errors, report.Warnings, counts)
	for _, f := range report.Findings {
		t.Logf("%s %s: %s", f.Severity, f.Code, f.Message)
	}
	if report.PreviewCount != 4 {
		t.Fatalf("expected 4 audited previews, got %d", report.PreviewCount)
	}
	if report.Errors < 0 || report.Warnings < 0 {
		t.Fatalf("invalid audit counts: %#v", report)
	}
}
