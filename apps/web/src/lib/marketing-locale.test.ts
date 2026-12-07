import test from "node:test";
import assert from "node:assert/strict";
import { resolveMarketingLocale } from "./marketing-locale.ts";

test("marketing defaults to Arabic when lang is missing", async () => {
  assert.equal(await resolveMarketingLocale(Promise.resolve({})), "ar");
});

test("marketing selects English only for lang=en", async () => {
  assert.equal(await resolveMarketingLocale(Promise.resolve({ lang: "en" })), "en");
});

test("marketing falls back to Arabic for unsupported locales", async () => {
  assert.equal(await resolveMarketingLocale(Promise.resolve({ lang: "fr" })), "ar");
});
