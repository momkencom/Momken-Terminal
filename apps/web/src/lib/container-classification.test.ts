import test from "node:test";
import assert from "node:assert/strict";
import { isDatabaseContainer } from "./container-classification.ts";

test("recognizes common database images and names", () => {
  assert.equal(isDatabaseContainer({ name: "primary-db", image: "postgres:17" }), true);
  assert.equal(isDatabaseContainer({ name: "cache", image: "redis:7" }), true);
  assert.equal(isDatabaseContainer({ name: "mongo", image: "mongo:8" }), true);
});

test("does not classify unrelated application containers as databases", () => {
  assert.equal(isDatabaseContainer({ name: "web", image: "node:22-alpine" }), false);
  assert.equal(isDatabaseContainer({ name: "api", image: "momken/api:latest" }), false);
});

test("classification is case insensitive and handles missing values", () => {
  assert.equal(isDatabaseContainer({ name: "MYSQL-PRIMARY", image: "MySQL:8" }), true);
  assert.equal(isDatabaseContainer({ name: "", image: "" }), false);
});
