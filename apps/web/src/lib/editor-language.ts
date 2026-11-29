const languageByExtension: Record<string, string> = {
  c: "c", cc: "cpp", cpp: "cpp", cs: "csharp", css: "css", go: "go", h: "cpp",
  html: "html", java: "java", js: "javascript", json: "json", jsx: "javascript",
  kt: "kotlin", md: "markdown", mjs: "javascript", php: "php", py: "python",
  rb: "ruby", rs: "rust", scss: "scss", sh: "shell", sql: "sql", svg: "xml",
  toml: "ini", ts: "typescript", tsx: "typescript", txt: "plaintext", xml: "xml",
  yaml: "yaml", yml: "yaml", dockerfile: "dockerfile", env: "ini",
};

export function editorLanguage(filename: string): string {
  const base = filename.split(/[\\/]/).pop()?.toLowerCase() ?? "";
  if (base === "dockerfile" || base.startsWith("dockerfile.")) return "dockerfile";
  if (base === ".env" || base.startsWith(".env.")) return "ini";
  const extension = base.includes(".") ? base.split(".").pop() ?? "" : base;
  return languageByExtension[extension] ?? "plaintext";
}

export function previewKind(filename: string): "image" | "pdf" | null {
  const extension = filename.split(".").pop()?.toLowerCase();
  if (["png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "ico"].includes(extension ?? "")) return "image";
  if (extension === "pdf") return "pdf";
  return null;
}
