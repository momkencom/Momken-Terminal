import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const installer = readFileSync(new URL("../../public/install.sh", import.meta.url), "utf8");

test("public Agent installer defaults to the production control plane", () => {
  assert.match(installer, /^SERVER_URL="https:\/\/terminal\.momken\.com"$/m);
  assert.doesNotMatch(installer, /^SERVER_URL="https:\/\/dev\.terminal\.momken\.com"$/m);
});

test("Agent installer still allows an explicit server override", () => {
  assert.match(installer, /--server\)\s+\[\[ \$# -ge 2 \]\].*SERVER_URL="\$2"/);
});
