"use client";

import { useState } from "react";
import { Copy, KeyRound, Plus, RefreshCw, ShieldCheck, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";

type Token = { id: string; name: string; scopes: string[]; created_at: string; last_used_at?: string; revoked_at?: string };

export function MCPTokenManager({ locale }: { locale: "ar" | "en" }) {
  const ar = locale === "ar";
  const endpoint = typeof window === "undefined" ? "/mcp" : `${window.location.origin}/mcp`;
  const [tokens, setTokens] = useState<Token[]>([]);
  const [name, setName] = useState("AI Agent");
  const [adminKey, setAdminKey] = useState("");
  const [write, setWrite] = useState(false);
  const [exec, setExec] = useState(false);
  const [createdToken, setCreatedToken] = useState("");
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const t = {
    title: ar ? "اتصال وكلاء الذكاء الاصطناعي" : "AI agent connections",
    adminKey: ar ? "مفتاح إدارة MCP من ملف .env" : "MCP administration key from server .env",
    desc: ar ? "أنشئ رموز وصول مستقلة لربط وكلاء MCP بأجهزتك." : "Create scoped tokens to connect MCP-compatible AI agents to your devices.",
    name: ar ? "اسم الاتصال" : "Connection name", create: ar ? "إنشاء رمز" : "Create token", read: ar ? "قراءة وتشخيص" : "Read & diagnostics", write: ar ? "تعديل الملفات" : "Write files", exec: ar ? "تنفيذ أوامر SSH" : "Run SSH commands",
    readHint: ar ? "عرض الخوادم والملفات ونتائج التشخيص" : "List devices, browse and read files, run diagnostics", writeHint: ar ? "يتضمن القراءة، ويتيح تعديل الملفات مع نسخ احتياطية" : "Includes read access; writes version-checked files with backups", execHint: ar ? "صلاحية عالية: تسمح بتنفيذ أوامر على الخادم البعيد" : "High privilege: allows commands to run on remote devices", endpoint: ar ? "عنوان MCP" : "MCP endpoint", copy: ar ? "نسخ" : "Copy", created: ar ? "تم إنشاء الرمز. انسخه الآن؛ لن يظهر مرة أخرى." : "Token created. Copy it now; it will not be shown again.", tokens: ar ? "الرموز" : "Tokens", revoke: ar ? "إلغاء" : "Revoke", active: ar ? "نشط" : "Active", revoked: ar ? "ملغى" : "Revoked", lastUsed: ar ? "آخر استخدام" : "Last used", never: ar ? "لم يستخدم بعد" : "Never used", empty: ar ? "لم تنشئ رموزاً بعد." : "No tokens created yet.", security: ar ? "لا يتم تخزين الرمز السري إلا بعد تجزئته. لا تمنح الوكيل صلاحية التنفيذ إلا عند الحاجة." : "Only a one-way token hash is stored. Grant command execution only when needed.", refresh: ar ? "تحديث" : "Refresh", loading: ar ? "جارٍ التحميل…" : "Loading…", copied: ar ? "تم النسخ" : "Copied", revokeConfirm: ar ? "إلغاء هذا الرمز؟ سيفقد الوكيل الوصول فوراً." : "Revoke this token? The agent will lose access immediately.",
  };

  async function loadTokens() {
    if (!adminKey.trim()) { setLoading(false); setTokens([]); return; }
    setLoading(true);
    try {
      const response = await fetch("/api/v1/mcp/tokens", { cache: "no-store", headers: { "X-Momken-Admin-Key": adminKey } });
      if (!response.ok) throw new Error("Could not load MCP tokens");
      setTokens(await response.json() as Token[]);
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not load tokens"); }
    finally { setLoading(false); }
  }

  async function createToken() {
    if (!name.trim()) return;
    setBusy(true);
    try {
      const scopes = ["read", ...(write || exec ? ["write"] : []), ...(exec ? ["exec"] : [])];
      const response = await fetch("/api/v1/mcp/tokens", { method: "POST", headers: { "Content-Type": "application/json", "X-Momken-Admin-Key": adminKey }, body: JSON.stringify({ name: name.trim(), scopes }) });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "Could not create token");
      setCreatedToken(result.token as string);
      setTokens((current) => [result.item as Token, ...current]);
      toast.success(ar ? "تم إنشاء رمز MCP" : "MCP token created");
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not create token"); }
    finally { setBusy(false); }
  }

  async function revokeToken(id: string) {
    if (!window.confirm(t.revokeConfirm)) return;
    try {
      const response = await fetch(`/api/v1/mcp/tokens/${id}`, { method: "DELETE", headers: { "X-Momken-Admin-Key": adminKey } });
      if (!response.ok) throw new Error("Could not revoke token");
      setTokens((current) => current.map((token) => token.id === id ? { ...token, revoked_at: new Date().toISOString() } : token));
      toast.success(ar ? "تم إلغاء الرمز" : "Token revoked");
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not revoke token"); }
  }

  async function copy(value: string) {
    try { await navigator.clipboard.writeText(value); toast.success(t.copied); }
    catch { toast.error(ar ? "تعذر النسخ" : "Could not copy"); }
  }

  return <div className="space-y-4" dir={ar ? "rtl" : "ltr"}>
    <Card>
      <CardHeader><CardTitle className="flex items-center gap-2"><KeyRound className="size-5" />{t.title}</CardTitle><CardDescription>{t.desc}</CardDescription></CardHeader>
      <CardContent className="space-y-4">
        <div className="grid gap-2"><label className="text-sm font-medium">{t.adminKey}</label><Input type="password" value={adminKey} onChange={(event) => setAdminKey(event.target.value)} autoComplete="off" placeholder="MCP_ADMIN_KEY" onBlur={() => void loadTokens()} /></div>
        <div className="grid gap-2"><label className="text-sm font-medium">{t.name}</label><Input value={name} onChange={(event) => setName(event.target.value)} maxLength={80} /></div>
        <div className="space-y-3 rounded-lg border p-3">
          <label className="flex items-start gap-3"><input type="checkbox" checked readOnly className="mt-1 accent-primary" /><span className="space-y-0.5"><span className="block text-sm font-medium">{t.read}</span><span className="block text-xs text-muted-foreground">{t.readHint}</span></span></label>
          <label className="flex items-start gap-3"><input type="checkbox" checked={write || exec} onChange={(event) => { setWrite(event.target.checked); if (!event.target.checked) setExec(false); }} className="mt-1 accent-primary" /><span className="space-y-0.5"><span className="block text-sm font-medium">{t.write}</span><span className="block text-xs text-muted-foreground">{t.writeHint}</span></span></label>
          <label className="flex items-start gap-3"><input type="checkbox" checked={exec} onChange={(event) => { setExec(event.target.checked); if (event.target.checked) setWrite(true); }} className="mt-1 accent-primary" /><span className="space-y-0.5"><span className="block text-sm font-medium">{t.exec}</span><span className="block text-xs text-muted-foreground">{t.execHint}</span></span></label>
        </div>
        <Button onClick={() => void createToken()} disabled={busy || !name.trim() || adminKey.length < 32}><Plus data-icon="inline-start" />{t.create}</Button>
        {createdToken && <div className="space-y-2 rounded-lg border border-primary/30 bg-primary/5 p-3">
          <p className="text-sm font-medium">{t.created}</p>
          <div className="flex gap-2"><Input readOnly value={createdToken} className="font-mono text-xs" /><Button variant="outline" onClick={() => void copy(createdToken)}><Copy data-icon="inline-start" />{t.copy}</Button></div>
          <p className="break-all font-mono text-xs text-muted-foreground">{t.endpoint}: {endpoint}</p>
          <Button size="sm" variant="ghost" onClick={() => setCreatedToken("")}>{ar ? "إخفاء الرمز" : "Hide token"}</Button>
        </div>}
        <p className="flex items-start gap-2 text-xs text-muted-foreground"><ShieldCheck className="mt-0.5 size-4 shrink-0" />{t.security}</p>
      </CardContent>
    </Card>
    <Card>
      <CardHeader className="flex-row items-center justify-between"><div><CardTitle>{t.tokens}</CardTitle><CardDescription>{tokens.length} · {endpoint}</CardDescription></div><Button size="icon" variant="outline" onClick={() => void loadTokens()} disabled={loading || adminKey.length < 32} aria-label={t.refresh}><RefreshCw className="size-4" /></Button></CardHeader>
      <CardContent className="space-y-3">
        {!adminKey.trim() ? <p className="text-sm text-muted-foreground">{t.adminKey}</p> : loading ? <p className="text-sm text-muted-foreground">{t.loading}</p> : tokens.length === 0 ? <p className="text-sm text-muted-foreground">{t.empty}</p> : tokens.map((token) => <div key={token.id} className="flex flex-col gap-2 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="min-w-0 space-y-1"><div className="flex flex-wrap items-center gap-2"><span className="font-medium">{token.name}</span><Badge variant={token.revoked_at ? "secondary" : "default"}>{token.revoked_at ? t.revoked : t.active}</Badge>{token.scopes.map((scope) => <Badge key={scope} variant="outline">{scope}</Badge>)}</div><p className="text-xs text-muted-foreground">{t.lastUsed}: {token.last_used_at ? new Date(token.last_used_at).toLocaleString(ar ? "ar" : "en") : t.never}</p></div>
          {!token.revoked_at && <Button size="sm" variant="destructive" onClick={() => void revokeToken(token.id)}><Trash2 data-icon="inline-start" />{t.revoke}</Button>}
        </div>)}
      </CardContent>
    </Card>
  </div>;
}
