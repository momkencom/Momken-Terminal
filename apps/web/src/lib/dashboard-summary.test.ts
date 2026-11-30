import test from "node:test";
import assert from "node:assert/strict";
import { getDashboardSummary } from "./dashboard-summary.ts";

test("dashboard summary counts SSH and agent devices from live host records", () => {
  const summary = getDashboardSummary([
    { connection_type: "ssh" },
    { connection_type: "agent", agent_online: true },
    { connection_type: "agent", agent_online: false },
    {},
  ]);

  assert.deepEqual(summary, {
    total: 4,
    ssh: 2,
    agents: 2,
    onlineAgents: 1,
    offlineAgents: 1,
  });
});

test("dashboard summary handles an empty inventory", () => {
  assert.deepEqual(getDashboardSummary([]), {
    total: 0,
    ssh: 0,
    agents: 0,
    onlineAgents: 0,
    offlineAgents: 0,
  });
});
