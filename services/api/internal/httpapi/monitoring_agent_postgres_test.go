package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
)

func TestRunMonitoringCommandUsesOutboundAgent(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	var agentHostID string
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type) VALUES($1,'agent-monitor','agent',22,'agent','agent','agent') RETURNING id::text`, f.userID).Scan(&agentHostID); err != nil {
		t.Fatal(err)
	}

	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var id string
			err := f.db.QueryRow(`SELECT id::text FROM agent_commands WHERE host_id=$1 AND state IN ('queued','running') ORDER BY created_at LIMIT 1`, agentHostID).Scan(&id)
			if err == nil {
				_, _ = f.db.Exec(`UPDATE agent_commands SET state='completed',output='agent-monitor-ok',exit_code=0,completed_at=now() WHERE id=$1`, id)
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	output, code, truncated, err := f.handler.runMonitoringCommand(ctx, terminal.HostConfig{ID: agentHostID, AuthType: "agent"}, "printf monitor-check", 3*time.Second)
	if err != nil {
		t.Fatalf("run monitoring command through Agent: %v", err)
	}
	if code != 0 || truncated || output != "agent-monitor-ok" {
		t.Fatalf("agent command result = %q, code=%d, truncated=%t", output, code, truncated)
	}
	<-workerDone
}

func TestHostMonitoringCollectsAndPersistsConnectorAgentMetrics(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	var agentHostID string
	if err := f.db.QueryRow(`INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type) VALUES($1,'agent-live-monitor','agent',22,'agent','agent','agent') RETURNING id::text`, f.userID).Scan(&agentHostID); err != nil {
		t.Fatal(err)
	}

	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		processed := 0
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) && processed < 4 {
			var id, command string
			err := f.db.QueryRow(`SELECT id::text,command FROM agent_commands WHERE host_id=$1 AND state='queued' ORDER BY created_at LIMIT 1`, agentHostID).Scan(&id, &command)
			if err != nil {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			output := ""
			if strings.Contains(command, "hostname=") {
				output = "hostname=agent-device\nos=Test Linux\nkernel=6.1\nuptime_seconds=3600\nload_1m=0.25\nload_5m=0.20\nload_15m=0.10\nmemory_total_bytes=1000\nmemory_available_bytes=600\ndisk_total_bytes=10000\ndisk_used_bytes=4000\ndisk_available_bytes=6000"
			}
			if _, err := f.db.Exec(`UPDATE agent_commands SET state='completed',output=$2,exit_code=0,completed_at=now() WHERE id=$1 AND state='queued'`, id, output); err == nil {
				processed++
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/hosts/"+agentHostID+"/monitoring", nil)
	req.SetPathValue("id", agentHostID)
	response := httptest.NewRecorder()
	f.handler.hostMonitoring(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("monitoring status = %d, body=%s; want 200", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"hostname":"agent-device"`) {
		t.Fatalf("monitoring response does not contain Agent metrics: %s", response.Body.String())
	}
	<-workerDone
	var samples int
	if err := f.db.QueryRow(`SELECT count(*) FROM host_monitoring_samples WHERE host_id=$1 AND user_id=$2`, agentHostID, f.userID).Scan(&samples); err != nil {
		t.Fatal(err)
	}
	if samples != 1 {
		t.Fatalf("persisted monitoring samples = %d, want 1", samples)
	}
}
