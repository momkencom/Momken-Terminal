import assert from "node:assert/strict";
import test from "node:test";
import nextConfig from "../../next.config.ts";

test("proxies the public health endpoint to the API liveness handler", async () => {
  const rewrites = await nextConfig.rewrites?.();
  assert.ok(Array.isArray(rewrites));
  assert.ok(
    rewrites.some(
      (rule) => rule.source === "/healthz" && rule.destination.endsWith("/healthz"),
    ),
  );
});
