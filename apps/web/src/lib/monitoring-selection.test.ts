import test from "node:test";
import assert from "node:assert/strict";
import { getMonitoringHosts, resolveMonitorHostID } from "./monitoring-selection.ts";

test("includes Connector Agent devices in live monitoring choices", () => {
  const hosts = [
    { id: "ssh-host", connection_type: "ssh" },
    { id: "agent-host", connection_type: "agent" },
  ];
  assert.deepEqual(getMonitoringHosts(hosts), hosts);
  assert.equal(resolveMonitorHostID(getMonitoringHosts(hosts), "agent-host"), "agent-host");
});

test("keeps the selected host while it remains in the inventory", () => {
  assert.equal(resolveMonitorHostID([{ id: "host-a" }, { id: "host-b" }], "host-b"), "host-b");
});

test("falls back to the first host when selection is missing or stale", () => {
  const hosts = [{ id: "host-a" }, { id: "host-b" }];
  assert.equal(resolveMonitorHostID(hosts, ""), "host-a");
  assert.equal(resolveMonitorHostID(hosts, "removed-host"), "host-a");
});

test("returns an empty selection when no hosts exist", () => {
  assert.equal(resolveMonitorHostID([], "removed-host"), "");
});
