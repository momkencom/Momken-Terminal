import test from "node:test";
import assert from "node:assert/strict";
import { isApiReachable } from "./api-health.ts";

test("treats a successful API info response as reachable", () => {
  assert.equal(isApiReachable(200), true);
});

test("does not confuse an authorization response with an API outage", () => {
  assert.equal(isApiReachable(401), true);
  assert.equal(isApiReachable(403), true);
});

test("treats server and gateway failures as unavailable", () => {
  assert.equal(isApiReachable(500), false);
  assert.equal(isApiReachable(502), false);
  assert.equal(isApiReachable(503), false);
});
