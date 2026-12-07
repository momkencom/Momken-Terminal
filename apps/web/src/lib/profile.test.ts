import test from "node:test";
import assert from "node:assert/strict";
import { getProfileDisplayName, getProfileInitials } from "./profile.ts";

test("profile display uses the authenticated account name and email", () => {
  assert.equal(getProfileDisplayName({ name: "AI Demo Admin", email: "ai.demo.admin@momken.com" }), "AI Demo Admin");
});
test("profile display falls back to email and then a generic label", () => {
  assert.equal(getProfileDisplayName({ name: " ", email: "operator@example.test" }), "operator@example.test");
  assert.equal(getProfileDisplayName({ name: "", email: "" }), "Admin");
});
test("profile initials derive from the authenticated display name or email", () => {
  assert.equal(getProfileInitials("AI Demo Admin", "ai.demo.admin@momken.com"), "AD");
  assert.equal(getProfileInitials("", "operator@example.test"), "OP");
});
