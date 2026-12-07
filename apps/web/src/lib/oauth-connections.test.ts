import assert from "node:assert/strict";
import test from "node:test";
import { formatOAuthConnectionDate } from "./oauth-connections.ts";

test("formats a valid connection timestamp in the selected locale", () => {
  const value = "2026-12-01T10:30:00.000Z";
  assert.equal(formatOAuthConnectionDate(value, "en"), new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)));
  assert.equal(formatOAuthConnectionDate(value, "ar"), new Intl.DateTimeFormat("ar", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)));
});

test("does not render invalid or missing timestamps as a misleading date", () => {
  assert.equal(formatOAuthConnectionDate("not-a-date", "en"), "—");
  assert.equal(formatOAuthConnectionDate("", "ar"), "—");
});
