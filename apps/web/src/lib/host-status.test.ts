import test from "node:test";
import assert from "node:assert/strict";
import { getHostStatus } from "./host-status.ts";

test("reports saved SSH hosts without implying a live connection", () => {
  assert.equal(getHostStatus({ connection_type: "ssh", agent_online: false }), "saved");
});
test("reports connected and disconnected agent-only hosts", () => {
  assert.equal(getHostStatus({ connection_type: "agent", agent_online: true }), "online");
  assert.equal(getHostStatus({ connection_type: "agent", agent_online: false }), "offline");
});
test("hybrid hosts use Agent online status but remain available through SSH when Agent is offline", () => {
  assert.equal(getHostStatus({ connection_type: "hybrid", agent_online: true }), "online");
  assert.equal(getHostStatus({ connection_type: "hybrid", agent_online: false }), "saved");
});
test("treats legacy hosts without a connection type as saved SSH hosts", () => {
  assert.equal(getHostStatus({}), "saved");
});
