package httpapi

import (
	"os"
	"strings"
	"testing"
)

func TestEphemeralDownloadLimitMigrationAllowsAgentDownloadLimit(t *testing.T) {
	migration, err := os.ReadFile("../../migrations/025_ephemeral_download_size_limit.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"ephemeral_download_links_file_size_check",
		"209715200",
	} {
		if !strings.Contains(string(migration), required) {
			t.Errorf("download size migration missing %q", required)
		}
	}
}
