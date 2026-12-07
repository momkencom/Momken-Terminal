import test from "node:test";
import assert from "node:assert/strict";
import { getDeviceConnectionLabel, getDeviceConnectionStatus } from "./device-connections.ts";

test("hybrid device exposes both channels in one identity", () => {
  const device = { connection_type: "hybrid" as const, agent_online: true };
  assert.equal(getDeviceConnectionLabel(device), "SSH + Agent");
  assert.equal(getDeviceConnectionStatus(device, "en"), "Agent online");
});

test("hybrid device reports SSH fallback when Agent is offline", () => {
  const device = { connection_type: "hybrid" as const, agent_online: false };
  assert.equal(getDeviceConnectionLabel(device), "SSH + Agent");
  assert.equal(getDeviceConnectionStatus(device, "en"), "SSH fallback ready");
});

test("legacy Agent-only and SSH-only devices keep their channel labels", () => {
  assert.equal(getDeviceConnectionLabel({ connection_type: "agent", agent_online: false }), "Agent");
  assert.equal(getDeviceConnectionStatus({ connection_type: "agent", agent_online: false }, "en"), "Offline");
  assert.equal(getDeviceConnectionLabel({ connection_type: "ssh", agent_online: false }), "SSH");
  assert.equal(getDeviceConnectionStatus({ connection_type: "ssh", agent_online: false }, "en"), "SSH ready");
});

test("Agent enrollment candidates are SSH-first and exclude Agent-only or already hybrid devices", async () => {
  const { getSSHEnrollmentCandidates } = await import("./device-connections.ts");
  const devices = [
    { id: "ssh-1", connection_type: "ssh" as const },
    { id: "agent-1", connection_type: "agent" as const },
    { id: "hybrid-1", connection_type: "hybrid" as const },
  ];
  assert.deepEqual(getSSHEnrollmentCandidates(devices).map((device) => device.id), ["ssh-1"]);
});

test("Agent enrollment requires an explicitly selected existing SSH device", async () => {
  const { getAgentEnrollmentPayload } = await import("./device-connections.ts");
  assert.equal(getAgentEnrollmentPayload(""), null);
  assert.equal(getAgentEnrollmentPayload("   "), null);
  assert.deepEqual(getAgentEnrollmentPayload("ssh-1"), { host_id: "ssh-1" });
});
