import test from "node:test";
import assert from "node:assert/strict";
import { shouldShowSunIcon } from "./theme-hydration.ts";

test("keeps the server and initial client theme icon stable until mounted", () => {
  assert.equal(shouldShowSunIcon(false, "dark"), false);
  assert.equal(shouldShowSunIcon(false, "light"), false);
});

test("shows the sun icon only after mount when the resolved theme is dark", () => {
  assert.equal(shouldShowSunIcon(true, "dark"), true);
  assert.equal(shouldShowSunIcon(true, "light"), false);
});
