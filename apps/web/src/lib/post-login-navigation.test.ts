import test from "node:test";
import assert from "node:assert/strict";
import { getPostLoginDestination } from "./post-login-navigation.ts";

test("preserves the complete OAuth authorization URL after login", () => {
  const next = "/oauth/authorize?client_id=client-1&state=state-1&code_challenge=challenge";
  assert.equal(getPostLoginDestination(`?next=${encodeURIComponent(next)}`), next);
});

test("falls back to the app home for missing or unsafe destinations", () => {
  assert.equal(getPostLoginDestination(""), "/");
  assert.equal(getPostLoginDestination("?next=https%3A%2F%2Fevil.example"), "/");
  assert.equal(getPostLoginDestination("?next=%2F%2Fevil.example"), "/");
});
