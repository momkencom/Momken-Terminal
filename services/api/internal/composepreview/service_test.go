package composepreview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectLookupRejectsUnknownProjects(t *testing.T) {
	s := New(map[string]Project{"momken-health": {Root: t.TempDir(), Target: ":app"}}, "/bin/true")
	if _, err := s.project("momken-erp"); err == nil {
		t.Fatal("expected unknown project to be rejected")
	}
}

func TestPreviewFQNValidationRejectsShellSyntax(t *testing.T) {
	for _, fqn := range []string{"", "com.momken.health.MainActivityKt.HomePreview", "com.example.AppKt.Preview_2"} {
		if fqn == "" {
			continue
		}
		if err := validateFQN(fqn); err != nil {
			t.Errorf("valid FQN %q rejected: %v", fqn, err)
		}
	}
	for _, fqn := range []string{"; touch /tmp/pwned", "../Preview", "com.example.Preview && id", "com.example.Preview --help"} {
		if err := validateFQN(fqn); err == nil {
			t.Errorf("unsafe FQN %q was accepted", fqn)
		}
	}
}

func TestListUsesProjectScopedAndroidCLIAndParsesPreviews(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "gradle"), 0755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "android")
	script := "#!/bin/sh\nprintf '%s' '{\"success\":true,\"previews\":[{\"methodFqn\":\"com.example.AppKt.HomePreview\",\"name\":\"Home\"}]}'\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	s := New(map[string]Project{"momken-health": {Root: root, Target: ":app"}}, bin)
	got, err := s.List(context.Background(), "momken-health")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Previews) != 1 || got.Previews[0].Name != "Home" {
		t.Fatalf("unexpected preview list: %#v", got)
	}
	if !strings.Contains(got.Project, "momken-health") {
		t.Fatalf("project identity missing: %q", got.Project)
	}
}

func TestRenderCollectsPNGFilesFromNestedOutputDirectories(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(t.TempDir(), "android")
	script := `#!/bin/sh
if [ "$2" = "list" ]; then
  printf '%s' '{"success":true,"previews":[{"methodFqn":"com.example.AppKt.HomePreview","name":"Home"}]}'
  exit 0
fi
out=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "--output" ]; then shift; out="$1"; fi
  shift
done
mkdir -p "$out/com/example"
printf '\211PNG\r\n\032\n' > "$out/com/example/HomePreview.png"
echo '{"success":true}'
`
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	s := New(map[string]Project{"momken-health": {Root: root, Target: ":app"}}, bin)
	got, err := s.Render(context.Background(), "momken-health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 1 {
		t.Fatalf("expected one nested PNG, got %d", len(got.Images))
	}
}
