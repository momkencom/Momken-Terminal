import test from "node:test";
import assert from "node:assert/strict";
import { getLoginRedirectPath, hasSessionCookie } from "./auth-proxy.ts";

test("requires a non-empty session cookie before rendering the dashboard", () => {
  assert.equal(hasSessionCookie(undefined), false);
  assert.equal(hasSessionCookie(""), false);
  assert.equal(hasSessionCookie("   "), false);
  assert.equal(hasSessionCookie("session-token"), true);
});

test("preserves the requested dashboard location when redirecting to login", () => {
  assert.equal(
    getLoginRedirectPath("/", "?section=hosts"),
    "/login?next=%2F%3Fsection%3Dhosts",
  );
});
