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

export function ExternalMCPIntegrations({ locale }: Props) {
  const ar = locale === "ar";
  const [items, setItems] = useState<Integration[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [busyID, setBusyID] = useState("");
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
              <CardDescription>{ar ? "الحالة الحالية لا تعني أن خادم المزوّد تم الاتصال به." : "The current state does not mean the provider server has been contacted."}</CardDescription>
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
                    <Badge variant="secondary">{ar ? "بانتظار الإعداد" : item.state.replaceAll("_", " ")}</Badge>
                  </div>
                  <p className="break-all text-xs text-muted-foreground" dir="ltr">{item.endpoint_url}</p>
                  <p className="text-xs text-muted-foreground">{item.provider_key} · {item.transport} · {item.auth_mode}</p>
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
