"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { RefreshCw, Plus, Trash2, Server, ShieldCheck, Wrench } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

type Props = { locale: "ar" | "en" };
type Host = { id: string; name: string; connection_type?: "ssh" | "agent" | "hybrid"; agent_online?: boolean };
type LocalServer = {
  id: string; name: string; description: string; target: "device" | "terminal_host";
  host_id?: string; command: string; working_directory?: string; enabled: boolean;
  approval_required: boolean; state: string; created_at: string;
};
type LocalTool = { name: string; description: string; input_schema: unknown; enabled: boolean };

const fieldClass = "w-full rounded-md border border-input bg-background px-3 py-2 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring";

export function LocalMCPManager({ locale }: Props) {
  const ar = locale === "ar";
  const [hosts, setHosts] = useState<Host[]>([]);
  const [servers, setServers] = useState<LocalServer[]>([]);
  const [tools, setTools] = useState<Record<string, LocalTool[]>>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [busyID, setBusyID] = useState("");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [target, setTarget] = useState<"device" | "terminal_host">("device");
  const [hostID, setHostID] = useState("");
  const [command, setCommand] = useState("");
  const [argsText, setArgsText] = useState("");
  const [workingDirectory, setWorkingDirectory] = useState("");
  const [environmentText, setEnvironmentText] = useState("{}");
  const [approvalRequired, setApprovalRequired] = useState(false);

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const [hostResponse, serverResponse] = await Promise.all([
        fetch("/api/v1/hosts", { cache: "no-store" }),
        fetch("/api/v1/mcp/local-servers", { cache: "no-store" }),
      ]);
      if (!hostResponse.ok || !serverResponse.ok) throw new Error(ar ? "تعذر تحميل خوادم MCP المحلية" : "Could not load local MCP servers");
      const [hostItems, serverItems] = await Promise.all([hostResponse.json(), serverResponse.json()]);
      setHosts((hostItems as Host[]).filter((host) => host.connection_type === "agent" || host.connection_type === "hybrid"));
      setServers(serverItems as LocalServer[]);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Request failed");
    } finally {
      setLoading(false);
    }
  }, [ar]);

  useEffect(() => { void Promise.resolve().then(() => refresh()); }, [refresh]);

  async function createServer(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    try {
      let environment: Record<string, string>;
      try { environment = JSON.parse(environmentText) as Record<string, string>; }
      catch { throw new Error(ar ? "متغيرات البيئة يجب أن تكون JSON صالحاً" : "Environment must be valid JSON"); }
      if (!environment || Array.isArray(environment) || typeof environment !== "object") throw new Error(ar ? "متغيرات البيئة يجب أن تكون كائناً" : "Environment must be a JSON object");
      const payload = {
        name, description, target, host_id: target === "device" ? hostID : "",
        command, args: argsText.split("\n").map((line) => line.trim()).filter(Boolean),
        working_directory: workingDirectory, environment, approval_required: approvalRequired,
      };
      const response = await fetch("/api/v1/mcp/local-servers", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload),
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not create local MCP server");
      setName(""); setDescription(""); setCommand(""); setArgsText(""); setWorkingDirectory(""); setEnvironmentText("{}"); setApprovalRequired(false);
      toast.success(ar ? "تمت إضافة خادم MCP المحلي" : "Local MCP server added");
      await refresh();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not create local MCP server");
    } finally { setSaving(false); }
  }

  async function toggleServer(server: LocalServer) {
    setBusyID(server.id);
    try {
      const action = server.enabled ? "disable" : "enable";
      const response = await fetch(`/api/v1/mcp/local-servers/${server.id}/${action}`, { method: "POST" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not update server");
      await refresh();
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not update server"); }
    finally { setBusyID(""); }
  }

  async function refreshTools(server: LocalServer) {
    setBusyID(server.id);
    try {
      const response = await fetch(`/api/v1/mcp/local-servers/${server.id}/refresh`, { method: "POST" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not discover tools");
      toast.success(ar ? `تم اكتشاف ${body.discovered_count} أداة` : `Discovered ${body.discovered_count} tools`);
      await loadTools(server.id);
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not discover tools"); }
    finally { setBusyID(""); }
  }

  async function loadTools(id: string) {
    const response = await fetch(`/api/v1/mcp/local-servers/${id}/tools`, { cache: "no-store" });
    if (!response.ok) throw new Error("Could not load tools");
    const items = await response.json() as LocalTool[];
    setTools((current) => ({ ...current, [id]: items }));
  }

  async function toggleTool(serverID: string, tool: LocalTool) {
    setBusyID(serverID + ":" + tool.name);
    try {
      const response = await fetch(`/api/v1/mcp/local-servers/${serverID}/tools/${encodeURIComponent(tool.name)}`, {
        method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ enabled: !tool.enabled }),
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not update allowlist");
      await loadTools(serverID);
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not update allowlist"); }
    finally { setBusyID(""); }
  }

  async function deleteServer(server: LocalServer) {
    if (!window.confirm(ar ? `حذف الخادم "${server.name}"؟` : `Delete "${server.name}"?`)) return;
    setBusyID(server.id);
    try {
      const response = await fetch(`/api/v1/mcp/local-servers/${server.id}`, { method: "DELETE" });
      if (!response.ok) throw new Error("Could not delete local MCP server");
      setTools((current) => { const next = { ...current }; delete next[server.id]; return next; });
      await refresh();
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not delete server"); }
    finally { setBusyID(""); }
  }

  const availableHosts = hosts.filter((host) => host.connection_type === "agent" || host.connection_type === "hybrid");

  return (
    <div dir={ar ? "rtl" : "ltr"} className="space-y-5">
      <div>
        <h2 className="text-xl font-semibold">{ar ? "خوادم MCP المحلية" : "Local MCP servers"}</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {ar ? "أضف خوادم stdio على أجهزتك المرتبطة أو سجّل خادماً لمضيف Terminal. يتم تشفير وسائط التشغيل ومتغيرات البيئة ولا تظهر بعد الحفظ." : "Add stdio servers on enrolled devices or register a Terminal-host server. Process arguments and environment values are encrypted and write-only."}
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Plus className="size-4" />{ar ? "إضافة خادم محلي" : "Add a local server"}</CardTitle>
          <CardDescription>{ar ? "لا يتم استخدام Shell؛ كل وسيط يُرسل كعنصر مستقل." : "No shell is used; each argument is passed as a separate argv item."}</CardDescription>
        </CardHeader>
        <CardContent>
          <form className="space-y-3" onSubmit={(event) => void createServer(event)}>
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="space-y-1 text-sm"><span>{ar ? "الاسم" : "Name"}</span><Input required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} /></label>
              <label className="space-y-1 text-sm"><span>{ar ? "هدف التشغيل" : "Execution target"}</span>
                <select className={fieldClass} value={target} onChange={(e) => setTarget(e.target.value as "device" | "terminal_host")}>
                  <option value="device">{ar ? "جهاز مرتبط عبر Agent" : "Enrolled Agent device"}</option>
                  <option value="terminal_host">{ar ? "مضيف Momken Terminal" : "Momken Terminal host"}</option>
                </select>
              </label>
            </div>
            {target === "device" && <label className="block space-y-1 text-sm"><span>{ar ? "الجهاز" : "Device"}</span>
              <select className={fieldClass} required value={hostID} onChange={(e) => setHostID(e.target.value)}>
                <option value="">{ar ? "اختر جهازاً" : "Select a device"}</option>
                {availableHosts.map((host) => <option key={host.id} value={host.id}>{host.name}</option>)}
              </select>
            </label>}
            {target === "terminal_host" && <p className="rounded-md border border-dashed p-3 text-xs text-muted-foreground">{ar ? "يمكن حفظ التعريف الآن، لكن التفعيل ينتظر تجهيز Runner معزول على مضيف Terminal." : "The definition can be saved now, but activation waits for an isolated Terminal-host runner."}</p>}
            <label className="block space-y-1 text-sm"><span>{ar ? "وصف" : "Description"}</span><Input maxLength={1000} value={description} onChange={(e) => setDescription(e.target.value)} /></label>
            <label className="block space-y-1 text-sm"><span>{ar ? "المسار التنفيذي المطلق" : "Absolute executable path"}</span><Input required placeholder="/usr/local/bin/my-mcp-server" dir="ltr" value={command} onChange={(e) => setCommand(e.target.value)} /></label>
            <label className="block space-y-1 text-sm"><span>{ar ? "وسائط التشغيل (وسيط واحد في كل سطر)" : "Arguments (one argv item per line)"}</span><Textarea dir="ltr" rows={3} value={argsText} onChange={(e) => setArgsText(e.target.value)} placeholder={"--mode\nstdio"} /></label>
            <label className="block space-y-1 text-sm"><span>{ar ? "مجلد العمل (اختياري)" : "Working directory (optional)"}</span><Input dir="ltr" value={workingDirectory} onChange={(e) => setWorkingDirectory(e.target.value)} /></label>
            <label className="block space-y-1 text-sm"><span>{ar ? "متغيرات البيئة بصيغة JSON" : "Environment variables (JSON)"}</span><Textarea dir="ltr" rows={4} value={environmentText} onChange={(e) => setEnvironmentText(e.target.value)} /></label>
            <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={approvalRequired} onChange={(e) => setApprovalRequired(e.target.checked)} />{ar ? "طلب موافقة قبل استدعاء الأدوات" : "Require approval before tool calls"}</label>
            <Button type="submit" disabled={saving || (target === "device" && !hostID) || !name.trim() || !command.trim()}>
              {saving ? (ar ? "جارٍ الحفظ…" : "Saving…") : (ar ? "إضافة الخادم" : "Add server")}
            </Button>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-3">
            <div><CardTitle>{ar ? "الخوادم المسجلة" : "Registered servers"}</CardTitle><CardDescription>{ar ? "الأدوات المكتشفة لا تُفعّل إلا بعد السماح بها يدوياً." : "Discovered tools remain disabled until explicitly allowlisted."}</CardDescription></div>
            <Button size="icon" variant="outline" onClick={() => void refresh()} aria-label={ar ? "تحديث" : "Refresh"}><RefreshCw className="size-4" /></Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-3">
          {loading ? <p className="text-sm text-muted-foreground">{ar ? "جارٍ التحميل…" : "Loading…"}</p> :
            servers.length === 0 ? <p className="rounded-md border border-dashed p-5 text-center text-sm text-muted-foreground">{ar ? "لا توجد خوادم MCP محلية بعد." : "No local MCP servers configured yet."}</p> :
            servers.map((server) => (
              <div key={server.id} className="space-y-3 rounded-lg border p-3">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2"><Server className="size-4" /><p className="font-medium">{server.name}</p><Badge variant={server.enabled ? "default" : "secondary"}>{server.enabled ? (ar ? "مفعّل" : "Enabled") : (ar ? "متوقف" : "Disabled")}</Badge><Badge variant="outline">{server.target === "device" ? (ar ? "جهاز" : "Device") : (ar ? "مضيف Terminal" : "Terminal host")}</Badge></div>
                    <p className="break-all text-xs text-muted-foreground" dir="ltr">{server.command}</p>
                    <p className="text-xs text-muted-foreground">{server.target === "device" ? hosts.find((host) => host.id === server.host_id)?.name ?? server.host_id : (ar ? "يتطلب Runner معزولاً" : "Requires isolated runner")}</p>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {server.target === "device" && <Button size="sm" variant="outline" disabled={busyID === server.id} onClick={() => void toggleServer(server)}>{server.enabled ? (ar ? "تعطيل" : "Disable") : (ar ? "تفعيل" : "Enable")}</Button>}
                    <Button size="sm" variant="outline" disabled={!server.enabled || busyID === server.id} onClick={() => void refreshTools(server)}><Wrench className="me-1 size-3.5" />{ar ? "اكتشاف الأدوات" : "Discover tools"}</Button>
                    <Button size="icon" variant="ghost" disabled={busyID === server.id} onClick={() => void deleteServer(server)} aria-label={ar ? "حذف" : "Delete"}><Trash2 className="size-4" /></Button>
                  </div>
                </div>
                {tools[server.id] && <div className="space-y-2 border-t pt-3">
                  <p className="text-sm font-medium">{ar ? "قائمة السماح للأدوات" : "Tool allowlist"}</p>
                  {tools[server.id].length === 0 ? <p className="text-xs text-muted-foreground">{ar ? "لم يتم اكتشاف أدوات." : "No tools discovered."}</p> :
                    tools[server.id].map((tool) => <div key={tool.name} className="flex items-center justify-between gap-3 rounded-md bg-muted/40 p-2">
                      <div className="min-w-0"><p className="break-all text-sm font-medium">{tool.name}</p><p className="line-clamp-2 text-xs text-muted-foreground">{tool.description}</p></div>
                      <label className="flex shrink-0 items-center gap-2 text-xs"><input type="checkbox" checked={tool.enabled} disabled={busyID === server.id + ":" + tool.name} onChange={() => void toggleTool(server.id,tool)} />{tool.enabled ? (ar ? "مسموح" : "Allowed") : (ar ? "محظور" : "Blocked")}</label>
                    </div>)}
                </div>}
              </div>
            ))}
        </CardContent>
      </Card>
      <p className="flex items-start gap-2 text-xs text-muted-foreground"><ShieldCheck className="mt-0.5 size-4 shrink-0" />{ar ? "تُشفّر وسائط التشغيل ومتغيرات البيئة عند التخزين. لا تُعرض الأسرار في واجهة الإدارة أو سجلات التدقيق." : "Arguments and environment are encrypted at rest. Secrets are not returned in management responses or audit summaries."}</p>
    </div>
  );
}
