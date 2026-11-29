import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { editorLanguage, previewKind } from "./editor-language.ts";

describe("editorLanguage", () => {
  it("maps common source and config extensions", () => {
    assert.equal(editorLanguage("src/main.tsx"), "typescript");
    assert.equal(editorLanguage("server.go"), "go");
    assert.equal(editorLanguage("compose.yaml"), "yaml");
    assert.equal(editorLanguage("Dockerfile"), "dockerfile");
  });
  it("falls back safely for unknown extensions", () => {
    assert.equal(editorLanguage("archive.unknown"), "plaintext");
  });
});

describe("previewKind", () => {
  it("only allows known image and PDF extensions", () => {
    assert.equal(previewKind("photo.webp"), "image");
    assert.equal(previewKind("manual.PDF"), "pdf");
    assert.equal(previewKind("payload.exe"), null);
  });
});
