package httpapi

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"
)

func TestEphemeralDownloadTTLDefaultsToThirtyMinutes(t *testing.T) {
	t.Setenv("EPHEMERAL_DOWNLOAD_TTL_MINUTES", "")
	t.Setenv("EPHEMERAL_DOWNLOAD_MAX_TTL_MINUTES", "")
	ttl, err := ephemeralDownloadTTL(0)
	if err != nil || ttl != 30*time.Minute {
		t.Fatalf("ttl=%v err=%v", ttl, err)
	}
}

func TestEphemeralDownloadTTLHonorsConfiguredBounds(t *testing.T) {
	t.Setenv("EPHEMERAL_DOWNLOAD_TTL_MINUTES", "15")
	t.Setenv("EPHEMERAL_DOWNLOAD_MAX_TTL_MINUTES", "60")
	ttl, err := ephemeralDownloadTTL(45)
	if err != nil || ttl != 45*time.Minute {
		t.Fatalf("ttl=%v err=%v", ttl, err)
	}
	if _, err := ephemeralDownloadTTL(61); err == nil {
		t.Fatal("expected over-limit TTL to be rejected")
	}
}

func TestEphemeralDownloadTokenIsUnpredictableAndHashIsNotRawToken(t *testing.T) {
	token, hash, err := ephemeralDownloadToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 64 || len(hash) != 64 {
		t.Fatalf("unexpected token/hash lengths: %d/%d", len(token), len(hash))
	}
	if _, err := hex.DecodeString(token); err != nil {
		t.Fatalf("token is not hex: %v", err)
	}
	if token == hash {
		t.Fatal("stored token hash must differ from bearer token")
	}
}

func TestEphemeralDownloadMigrationsEnforceSingleUseAndExpiry(t *testing.T) {
	alertMigration, err := os.ReadFile("../../migrations/016_resource_alerts.sql")
	if err != nil {
		t.Fatal(err)
	}
	downloadMigration, err := os.ReadFile("../../migrations/017_ephemeral_download_links.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"resource_alert_events", "WHERE status = 'active'", "alert_key TEXT NOT NULL"} {
		if !strings.Contains(string(alertMigration), required) {
			t.Errorf("alert migration missing %q", required)
		}
	}
	for _, required := range []string{"token_hash TEXT PRIMARY KEY", "expires_at TIMESTAMPTZ NOT NULL", "consumed_at TIMESTAMPTZ", "file_size BIGINT"} {
		if !strings.Contains(string(downloadMigration), required) {
			t.Errorf("download migration missing %q", required)
		}
	}
}

func TestMCPDownloadLinkInputUsesSharedTTLPolicy(t *testing.T) {
	t.Setenv("EPHEMERAL_DOWNLOAD_TTL_MINUTES", "30")
	t.Setenv("EPHEMERAL_DOWNLOAD_MAX_TTL_MINUTES", "120")
	if _, err := ephemeralDownloadTTL(mcpDownloadLinkInput{ExpiresMinutes: 0}.ExpiresMinutes); err != nil {
		t.Fatalf("default MCP TTL should be accepted: %v", err)
	}
	if _, err := ephemeralDownloadTTL(mcpDownloadLinkInput{ExpiresMinutes: 120}.ExpiresMinutes); err != nil {
		t.Fatalf("maximum MCP TTL should be accepted: %v", err)
	}
	if _, err := ephemeralDownloadTTL(mcpDownloadLinkInput{ExpiresMinutes: 121}.ExpiresMinutes); err == nil {
		t.Fatal("MCP download link must reject TTL above configured maximum")
	}
}
