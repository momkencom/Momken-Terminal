package httpapi

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunAgentTaskRejectsUnsupportedCapabilityBeforeQueueing(t *testing.T) {
	f := newPostgresApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var before int
	if err := f.db.QueryRowContext(ctx, "SELECT count(*) FROM agent_commands WHERE user_id=$1", f.userID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	_, err := f.handler.runAgentTask(ctx, f.hostID, f.userID, "future_unsupported_task", map[string]any{}, time.Second)
	if !errors.Is(err, errAgentCapabilityUnsupported) {
		t.Fatalf("unsupported task error=%v", err)
	}
	var after int
	if err := f.db.QueryRowContext(ctx, "SELECT count(*) FROM agent_commands WHERE user_id=$1", f.userID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("unsupported task was queued: before=%d after=%d", before, after)
	}
}
