"use client";

import Editor from "@monaco-editor/react";
import { editorLanguage } from "@/lib/editor-language";

type Props = { filename: string; value: string; onChange: (value: string) => void; locale: "ar" | "en"; theme: "light" | "dark" };

export function MonacoFileEditor({ filename, value, onChange, locale, theme }: Props) {
  return <div className="h-[54vh] min-h-72 overflow-hidden rounded-md border" dir="ltr">
    <Editor
      height="100%"
      language={editorLanguage(filename)}
      value={value}
      onChange={(next) => onChange(next ?? "")}
      theme={theme === "dark" ? "vs-dark" : "light"}
      options={{
        automaticLayout: true,
        minimap: { enabled: false },
        fontSize: 13,
        lineNumbers: "on",
        scrollBeyondLastLine: false,
        wordWrap: "on",
        tabSize: 2,
        renderWhitespace: "selection",
        padding: { top: 12, bottom: 12 },
        quickSuggestions: true,
        suggestOnTriggerCharacters: true,
        accessibilitySupport: "auto",
      }}
      loading={<div className="grid h-full place-items-center text-sm text-muted-foreground">{locale === "ar" ? "جارٍ تحميل المحرر…" : "Loading editor…"}</div>}
    />
  </div>;
}
