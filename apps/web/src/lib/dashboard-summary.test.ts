import test from "node:test";
import assert from "node:assert/strict";
import { getDashboardSummary } from "./dashboard-summary.ts";

test("dashboard summary counts SSH and agent capabilities without duplicating hybrid device identities", () => {
  assert.deepEqual(getDashboardSummary([
    { connection_type: "ssh" },
    { connection_type: "agent", agent_online: true },
    { connection_type: "hybrid", agent_online: false },
    { connection_type: "hybrid", agent_online: true },
  ]), { total: 4, ssh: 3, agents: 3, onlineAgents: 2, offlineAgents: 1 });
});
test("dashboard summary handles an empty inventory", () => {
  assert.deepEqual(getDashboardSummary([]), { total: 0, ssh: 0, agents: 0, onlineAgents: 0, offlineAgents: 0 });
});
