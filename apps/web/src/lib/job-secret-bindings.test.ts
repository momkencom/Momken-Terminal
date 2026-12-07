import assert from "node:assert/strict";
import test from "node:test";
import { buildJobSecretRefs, getJobEligibleSecrets, type JobSecret } from "./job-secret-bindings.ts";

const secrets: JobSecret[] = [
  { id: "global-1", name: "GLOBAL_TOKEN", scope: "global", scope_ref: "", environment: "" },
  { id: "device-1", name: "DEVICE_TOKEN", scope: "device", scope_ref: "host-a", environment: "" },
  { id: "device-2", name: "OTHER_DEVICE", scope: "device", scope_ref: "host-b", environment: "" },
  { id: "staging-1", name: "STAGING_DB", scope: "environment", scope_ref: "", environment: "staging" },
  { id: "prod-1", name: "PROD_DB", scope: "environment", scope_ref: "", environment: "production" },
];

test("job secret picker only exposes global, matching-device and matching-environment secrets", () => {
  assert.deepEqual(getJobEligibleSecrets(secrets, "host-a", "staging").map((secret) => secret.id), ["global-1", "device-1", "staging-1"]);
});

test("job secret picker returns no choices without a selected host", () => {
  assert.deepEqual(getJobEligibleSecrets(secrets, "", "staging"), []);
});

test("job secret references contain IDs only and use the vault URI scheme", () => {
  assert.deepEqual(buildJobSecretRefs({ "staging-1": "DATABASE_URL", "global-1": "TOKEN" }, secrets), {
    DATABASE_URL: "vault://secrets/staging-1",
    TOKEN: "vault://secrets/global-1",
  });
});

test("job secret references reject invalid variable names and unavailable secrets", () => {
  assert.throws(() => buildJobSecretRefs({ "global-1": "DATABASE-URL" }, secrets), /Invalid environment/);
  assert.throws(() => buildJobSecretRefs({ "other-user-secret": "TOKEN" }, secrets), /not available/);
});

test("job secret references reject duplicate environment variable names", () => {
  assert.throws(() => buildJobSecretRefs({ "global-1": "TOKEN", "device-1": "TOKEN" }, secrets), /unique/);
});
