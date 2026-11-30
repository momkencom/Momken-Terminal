import test from "node:test";
import assert from "node:assert/strict";
import { resolveMonitorHostID } from "./monitoring-selection.ts";

test("keeps the selected SSH host while it remains in the inventory", () => {
  assert.equal(resolveMonitorHostID([{ id: "host-a" }, { id: "host-b" }], "host-b"), "host-b");
});

test("falls back to the first SSH host when selection is missing or stale", () => {
  const hosts = [{ id: "host-a" }, { id: "host-b" }];
  assert.equal(resolveMonitorHostID(hosts, ""), "host-a");
  assert.equal(resolveMonitorHostID(hosts, "removed-host"), "host-a");
});

test("returns an empty selection when no SSH hosts exist", () => {
  assert.equal(resolveMonitorHostID([], "removed-host"), "");
});
