import test from "node:test";
import assert from "node:assert/strict";
import {
  filterWorkspaceItems,
  getWorkspaceSectionFromSearch,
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

test("primary workspace navigation focuses on Agent and infrastructure operations", async () => {
  const { primaryWorkspaceSections } = await import("./workspace-navigation.ts");
  assert.deepEqual(primaryWorkspaceSections, ["connect", "hosts", "agents", "device", "docker", "databases", "processes", "settings"]);
  assert.equal(primaryWorkspaceSections.includes("terminal" as never), false);
  assert.equal(primaryWorkspaceSections.includes("files" as never), false);
});



test("resolves a valid workspace section from a deep link", () => {
  assert.equal(getWorkspaceSectionFromSearch("?section=settings"), "settings");
  assert.equal(getWorkspaceSectionFromSearch("?section=hosts"), "hosts");
});

test("ignores unknown workspace section deep links", () => {
  assert.equal(getWorkspaceSectionFromSearch("?section=admin"), undefined);
  assert.equal(getWorkspaceSectionFromSearch(""), undefined);
});
