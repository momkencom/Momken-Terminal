import test from "node:test";
import assert from "node:assert/strict";
import nextConfig from "../../next.config.ts";

test("allows the DEV reverse-proxy hostname for Next.js development resources", () => {
  assert.ok(nextConfig.allowedDevOrigins?.includes("dev.terminal.momken.com"));
});
