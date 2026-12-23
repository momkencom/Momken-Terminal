"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Plus, RefreshCw, Trash2, Globe2, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";

type Props = { locale: "ar" | "en" };
type Integration = {
  id: string;
  provider_key: string;
  display_name: string;
  endpoint_url: string;
  transport: string;
  auth_mode: string;
  state: string;
  created_at: string;
};
type IntegrationTool = { name: string; description: string; input_schema: Record<string, unknown>; enabled: boolean };

export function ExternalMCPIntegrations({ locale }: Props) {
  const ar = locale === "ar";
  const [items, setItems] = useState<Integration[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [busyID, setBusyID] = useState("");
  const [toolsByID, setToolsByID] = useState<Record<string, IntegrationTool[]>>({});
  const [expandedID, setExpandedID] = useState("");
  const [providerKey, setProviderKey] = useState("custom");
  const [displayName, setDisplayName] = useState("");
  const [endpointURL, setEndpointURL] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const response = await fetch("/api/v1/mcp/integrations", { cache: "no-store" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not load integrations");
      setItems(body as Integration[]);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Request failed");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void Promise.resolve().then(refresh); }, [refresh]);

  async function createIntegration(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    try {
      const response = await fetch("/api/v1/mcp/integrations", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          provider_key: providerKey,
          display_name: displayName,
          endpoint_url: endpointURL,
        }),
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not register integration");
      setDisplayName("");
      setEndpointURL("");
      toast.success(ar ? "تم تسجيل التكامل؛ الاتصال غير مفعّل بعد" : "Integration registered; connection is not enabled yet");
      await refresh();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not register integration");
    } finally {
      setSaving(false);
    }
  }

  async function discoverTools(item: Integration) {
    setBusyID(item.id);
    try {
      const response = await fetch(`/api/v1/mcp/integrations/${item.id}/refresh`, { method: "POST" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not discover MCP tools");
      setToolsByID((current) => ({ ...current, [item.id]: (body.tools ?? []).map((tool: IntegrationTool) => ({ ...tool, enabled: false })) }));
      setExpandedID(item.id);
      toast.success(ar ? `تم اكتشاف ${body.tool_count ?? 0} أداة` : `Discovered ${body.tool_count ?? 0} tools`);
      await refresh();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Tool discovery failed");
    } finally {
      setBusyID("");
    }
  }

  async function loadTools(item: Integration) {
    setBusyID(item.id);
    try {
      const response = await fetch(`/api/v1/mcp/integrations/${item.id}/tools`, { cache: "no-store" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not load MCP tools");
      setToolsByID((current) => ({ ...current, [item.id]: body as IntegrationTool[] }));
      setExpandedID(item.id);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not load MCP tools");
    } finally {
      setBusyID("");
    }
  }

  async function setToolEnabled(item: Integration, tool: IntegrationTool) {
    const key = `${item.id}:${tool.name}`;
    setBusyID(key);
    try {
      const response = await fetch(`/api/v1/mcp/integrations/${item.id}/tools/${encodeURIComponent(tool.name)}`, {
        method: "PUT", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enabled: !tool.enabled }),
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Could not update tool policy");
      setToolsByID((current) => ({ ...current, [item.id]: (current[item.id] ?? []).map((entry) => entry.name === tool.name ? { ...entry, enabled: body.enabled } : entry) }));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not update tool policy");
    } finally {
      setBusyID("");
    }
  }

  async function removeIntegration(item: Integration) {
    if (!window.confirm(ar ? `حذف التكامل "${item.display_name}"؟` : `Delete "${item.display_name}"?`)) return;
    setBusyID(item.id);
    try {
      const response = await fetch(`/api/v1/mcp/integrations/${item.id}`, { method: "DELETE" });
      if (!response.ok) {
        const body = await response.json();
        throw new Error(body.error ?? "Could not remove integration");
      }
      await refresh();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not remove integration");
    } finally {
      setBusyID("");
    }
  }

  return (
    <div dir={ar ? "rtl" : "ltr"} className="space-y-5">
      <div>
        <h2 className="text-xl font-semibold">{ar ? "تكاملات MCP الخارجية" : "External MCP integrations"}</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {ar
            ? "سجّل نقاط اتصال MCP الخارجية. التسجيل لا ينشئ اتصالاً شبكياً ولا يفعّل الأدوات حتى اكتمال التحقق والمصادقة."
            : "Register remote MCP endpoints. Registration does not make network requests or enable tools until endpoint verification and authentication are implemented."}
        </p>
      </div>
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Plus className="size-4" />{ar ? "تسجيل تكامل" : "Register an integration"}</CardTitle>
          <CardDescription>{ar ? "يجب أن يكون العنوان HTTPS على المنفذ 443 ومن دون بيانات اعتماد أو query string." : "The endpoint must use HTTPS on port 443 and contain no credentials or query string."}</CardDescription>
        </CardHeader>
        <CardContent>
          <form className="grid gap-3 sm:grid-cols-2" onSubmit={(event) => void createIntegration(event)}>
            <label className="space-y-1 text-sm">
              <span>{ar ? "معرّف المزوّد" : "Provider key"}</span>
              <Input required maxLength={80} value={providerKey} onChange={(event) => setProviderKey(event.target.value)} />
            </label>
            <label className="space-y-1 text-sm">
              <span>{ar ? "الاسم المعروض" : "Display name"}</span>
              <Input required maxLength={120} value={displayName} onChange={(event) => setDisplayName(event.target.value)} />
            </label>
            <label className="space-y-1 text-sm sm:col-span-2">
              <span>{ar ? "عنوان MCP عبر HTTPS" : "MCP HTTPS endpoint"}</span>
              <Input required maxLength={2048} dir="ltr" placeholder="https://mcp.example.com/mcp" value={endpointURL} onChange={(event) => setEndpointURL(event.target.value)} />
            </label>
            <div className="sm:col-span-2">
              <Button type="submit" disabled={saving || !providerKey.trim() || !displayName.trim() || !endpointURL.trim()}>
                {saving ? (ar ? "جارٍ التسجيل…" : "Registering…") : (ar ? "تسجيل التكامل" : "Register integration")}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-3">
            <div>
              <CardTitle>{ar ? "التكاملات المسجلة" : "Registered integrations"}</CardTitle>
              <CardDescription>{ar ? "يمكنك تحديث قائمة الأدوات وإدارة السماح لكل أداة." : "Refresh discovered tools and manage the allowlist for each tool."}</CardDescription>
            </div>
            <Button size="icon" variant="outline" onClick={() => void refresh()} aria-label={ar ? "تحديث" : "Refresh"}><RefreshCw className="size-4" /></Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-3">
          {loading ? <p className="text-sm text-muted-foreground">{ar ? "جارٍ التحميل…" : "Loading…"}</p> :
            items.length === 0 ? <p className="rounded-md border border-dashed p-5 text-center text-sm text-muted-foreground">{ar ? "لا توجد تكاملات خارجية مسجلة." : "No external integrations registered."}</p> :
            items.map((item) => (
              <div key={item.id} className="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-3">
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Globe2 className="size-4" />
                    <p className="font-medium">{item.display_name}</p>
                    <Badge variant="secondary">{item.state.replaceAll("_", " ")}</Badge>
                  </div>
                  <p className="break-all text-xs text-muted-foreground" dir="ltr">{item.endpoint_url}</p>
                  <p className="text-xs text-muted-foreground">{item.provider_key} · {item.transport} · {item.auth_mode}</p>
                  <div className="flex flex-wrap gap-2 pt-2">
                    <Button size="sm" variant="outline" disabled={busyID === item.id} onClick={() => void discoverTools(item)}><RefreshCw className="me-1 size-3.5" />{ar ? "اكتشاف الأدوات" : "Discover tools"}</Button>
                    <Button size="sm" variant="ghost" disabled={busyID === item.id} onClick={() => expandedID === item.id ? setExpandedID("") : void loadTools(item)}>{ar ? "عرض الأدوات" : "View tools"}</Button>
                  </div>
                  {expandedID === item.id && <div className="mt-3 space-y-2 rounded-md bg-muted/40 p-3">
                    {(toolsByID[item.id] ?? []).length === 0 ? <p className="text-xs text-muted-foreground">{ar ? "لا توجد أدوات مكتشفة بعد." : "No tools discovered yet."}</p> : (toolsByID[item.id] ?? []).map((tool) => <div key={tool.name} className="flex flex-wrap items-start justify-between gap-2 border-b pb-2 last:border-0 last:pb-0">
                      <div className="min-w-0"><p className="break-all text-sm font-medium">{tool.name}</p><p className="text-xs text-muted-foreground">{tool.description}</p></div>
                      <Button size="sm" variant={tool.enabled ? "default" : "outline"} disabled={busyID === `${item.id}:${tool.name}`} onClick={() => void setToolEnabled(item, tool)}>{tool.enabled ? (ar ? "مفعّلة" : "Enabled") : (ar ? "تفعيل" : "Enable")}</Button>
                    </div>)}
                  </div>}
                </div>
                <Button size="icon" variant="ghost" disabled={busyID === item.id} onClick={() => void removeIntegration(item)} aria-label={ar ? "حذف" : "Delete"}>
                  <Trash2 className="size-4" />
                </Button>
              </div>
            ))}
        </CardContent>
      </Card>
      <p className="flex items-start gap-2 text-xs text-muted-foreground">
        <ShieldCheck className="mt-0.5 size-4 shrink-0" />
        {ar
          ? "لا تُخزّن بيانات اعتماد في هذه المرحلة. سيتم رفض عناوين IP والمضيفين المحليين، وتظل حماية DNS وSSRF مطلوبة قبل أي اتصال."
          : "Credentials are not stored at this stage. IP literals and local hostnames are rejected; DNS pinning and full SSRF defenses remain mandatory before any connection."}
      </p>
    </div>
  );
}
