import test from "node:test";
import assert from "node:assert/strict";
import {
  filterWorkspaceItems,
  getWorkspaceItem,
} from "./workspace-navigation.ts";

const items = [
  { id: "hosts", label: "Devices", keywords: ["servers", "ssh"] },
  { id: "terminal", label: "Terminal", keywords: ["shell", "pty"] },
  { id: "files", label: "Files", keywords: ["sftp", "browser"] },
  { id: "agents", label: "AI agents & MCP", keywords: ["oauth", "tokens"] },
] as const;

test("workspace navigation resolves only supported destinations", () => {
  assert.equal(getWorkspaceItem(items, "files")?.label, "Files");
  assert.equal(getWorkspaceItem(items, "settings"), undefined);
});

test("workspace navigation searches labels and keywords without case sensitivity", () => {
  assert.deepEqual(
    filterWorkspaceItems(items, "SFTP").map((item) => item.id),
    ["files"],
  );
  assert.deepEqual(filterWorkspaceItems(items, "  "), items);
});
