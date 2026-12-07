package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/agentprotocol"
)

func TestAgentNextReturnsHybridFilesystemTaskKindAndPayload(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx := context.Background()
	const agentToken = "mta_hybrid_poll_test_token"
	var hostID string
	q1 := "INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,connection_type,agent_token_hash,agent_last_seen_at) VALUES($1,'hybrid-poll','127.0.0.1',22,'tester','password','hybrid',$2,now()) RETURNING id::text"
	if err := f.db.QueryRowContext(ctx, q1, f.userID, agentprotocol.TokenHash(agentToken)).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	var taskID string
	q2 := "INSERT INTO agent_commands(host_id,user_id,command,timeout_seconds,task_kind,payload) VALUES($1,$2,'',15,'fs_list',$3::jsonb) RETURNING id::text"
	if err := f.db.QueryRowContext(ctx, q2, hostID, f.userID, "{\"path\":\"/tmp\"}").Scan(&taskID); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/agent/v1/next", nil)
	req.Header.Set("Authorization", "Bearer "+agentToken)
	req.Header.Set("X-Momken-Agent-Version", "integration-test")
	rec := httptest.NewRecorder()
	f.handler.agentNext(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("agentNext status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got agentCommandResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != taskID || got.TaskKind != "fs_list" || string(got.Payload) != "{\"path\":\"/tmp\"}" {
		t.Fatalf("agentNext returned incomplete task: %#v payload=%s", got, got.Payload)
	}

	var state string
	if err := f.db.QueryRowContext(ctx, "SELECT state FROM agent_commands WHERE id=$1", taskID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "running" {
		t.Fatalf("task state=%q want running", state)
	}
}
