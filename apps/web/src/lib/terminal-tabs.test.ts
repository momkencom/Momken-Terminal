import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { addTerminalTab, closeTerminalTab, type TerminalTab } from "./terminal-tabs.ts";

describe("terminal tab state", () => {
  const tabs: TerminalTab[] = [
    { id: "a", hostId: "host-a", label: "Production" },
    { id: "b", hostId: "host-b", label: "Staging" },
  ];

  it("adds a tab without changing existing tab identities", () => {
    const next = addTerminalTab(tabs, { id: "c", hostId: "host-c", label: "Development" });
    assert.deepEqual(next.map((tab) => tab.id), ["a", "b", "c"]);
    assert.equal(tabs.length, 2);
  });

  it("enforces the maximum number of concurrent tabs", () => {
    const full = Array.from({ length: 8 }, (_, i) => ({ id: String(i), hostId: "h", label: `T${i}` }));
    assert.equal(addTerminalTab(full, { id: "9", hostId: "h", label: "Overflow" }).length, 8);
  });

  it("chooses a neighboring active tab when closing the selected tab", () => {
    const result = closeTerminalTab(tabs, "b", "b");
    assert.deepEqual(result.tabs.map((tab) => tab.id), ["a"]);
    assert.equal(result.activeId, "a");
  });

  it("keeps the active tab when another tab closes", () => {
    const result = closeTerminalTab(tabs, "a", "b");
    assert.equal(result.activeId, "b");
  });
});
