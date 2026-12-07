package httpapi

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunningHybridAgentCommandIsNotMistakenForUnavailableAfterHeartbeatAges(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	var hostID string
	if err := f.db.QueryRow("INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,agent_last_seen_at) VALUES($1,'hybrid-running-command','agent',22,'agent','agent','hybrid',now()) RETURNING id::text", f.userID).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			var id string
			if err := f.db.QueryRow("SELECT id::text FROM agent_commands WHERE host_id=$1 AND state='queued' ORDER BY created_at LIMIT 1", hostID).Scan(&id); err == nil {
				_, _ = f.db.Exec("UPDATE agent_commands SET state='running',started_at=now() WHERE id=$1", id)
				_, _ = f.db.Exec("UPDATE hosts SET agent_last_seen_at=now()-interval '30 seconds' WHERE id=$1", hostID)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, _, err := f.handler.runAgentCommand(ctx, hostID, f.userID, "sleep 1", 2*time.Second)
	if errors.Is(err, errAgentUnavailable) {
		t.Fatalf("running Agent command must not trigger SSH fallback: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("command should remain pending until caller deadline; got %v", err)
	}
	<-workerDone
}

func TestRunningHybridAgentFilesystemTaskIsNotMistakenForUnavailableAfterHeartbeatAges(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	var hostID string
	if err := f.db.QueryRow("INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,agent_last_seen_at) VALUES($1,'hybrid-running-fs','agent',22,'agent','agent','hybrid',now()) RETURNING id::text", f.userID).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			var id string
			if err := f.db.QueryRow("SELECT id::text FROM agent_commands WHERE host_id=$1 AND state='queued' ORDER BY created_at LIMIT 1", hostID).Scan(&id); err == nil {
				_, _ = f.db.Exec("UPDATE agent_commands SET state='running',started_at=now() WHERE id=$1", id)
				_, _ = f.db.Exec("UPDATE hosts SET agent_last_seen_at=now()-interval '30 seconds' WHERE id=$1", hostID)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := f.handler.runAgentTask(ctx, hostID, f.userID, "fs_list", map[string]any{"path": "."}, 2*time.Second)
	if errors.Is(err, errAgentUnavailable) {
		t.Fatalf("running Agent filesystem task must not trigger SSH fallback: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("filesystem task should remain pending until caller deadline; got %v", err)
	}
	<-workerDone
}
