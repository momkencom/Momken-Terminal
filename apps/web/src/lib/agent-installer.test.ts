import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const installer = readFileSync(new URL("../../public/install.sh", import.meta.url), "utf8");

test("public Agent installer defaults to the Momken Terminal production control plane", () => {
  assert.match(installer, /^SERVER_URL="\$\{MOMKEN_TERMINAL_SERVER_URL:-https:\/\/terminal\.barakani\.com\}"$/m);
  assert.match(installer, /terminal\.momken\.com\|terminal\.barakani\.com\) INSTANCE="production"/);
  assert.doesNotMatch(installer, /^SERVER_URL="https:\/\/dev\.terminal\.momken\.com"$/m);
});

test("Agent installer still allows an explicit server override", () => {
  assert.match(installer, /--server\)\s+\[\[ \$# -ge 2 \]\].*SERVER_URL="\$2"/);
});

test("legacy production hostname remains a supported production instance", () => {
  assert.match(installer, /terminal\.momken\.com\|terminal\.barakani\.com\) INSTANCE="production"/);
});

test("Agent installer derives its client systemd service from APP_NAME", () => {
  assert.match(installer, /--app-name/);
  assert.match(installer, /APP_SLUG=/);
  assert.match(installer, /SERVICE="\$\{APP_SLUG\}-agent\.service"/);
  assert.match(installer, /Description=\$APP_NAME \$INSTANCE_LABEL Connector Agent/);
});
