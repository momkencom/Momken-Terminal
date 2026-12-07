"use client";

import { useCallback, useEffect, useState } from "react";
import { CheckCircle2, ExternalLink, LoaderCircle, PlugZap, RefreshCw, ShieldCheck, Smartphone, Unplug } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { formatOAuthConnectionDate } from "@/lib/oauth-connections";

type Locale = "ar" | "en";
type Connection = { client_id: string; client_name: string; connected_at: string; authorized_device_count: number };

const copy = {
  en: { title: "Connected applications", description: "Review third-party applications that have access to your Momken Terminal account.", refresh: "Refresh", loading: "Loading connected applications…", empty: "No connected applications", emptyHint: "Applications you authorize through OAuth will appear here.", connected: "Connected", connectedAt: "Connected", devices: "Authorized devices", device: "device(s)", disconnect: "Disconnect", confirmTitle: "Disconnect application?", confirmBody: "This revokes its access and refresh tokens and invalidates pending authorization codes for your account. The application will no longer be able to access your Terminal account.", cancel: "Cancel", confirm: "Disconnect application", disconnecting: "Disconnecting…", loadError: "Could not load connected applications", disconnectError: "Could not disconnect application", disconnected: "Application disconnected", securityTitle: "Your access stays under your control", securityBody: "Disconnecting an application revokes only your account's grants. It does not delete the application's global registration or affect other users.", unknown: "Unknown application", retry: "Try again" },
  ar: { title: "التطبيقات المتصلة", description: "راجع تطبيقات الطرف الثالث التي حصلت على إذن للوصول إلى حسابك في Momken Terminal.", refresh: "تحديث", loading: "جارٍ تحميل التطبيقات المتصلة…", empty: "لا توجد تطبيقات متصلة", emptyHint: "ستظهر هنا التطبيقات التي تسمح لها بالاتصال عبر OAuth.", connected: "متصل", connectedAt: "تاريخ الربط", devices: "الأجهزة المصرح بها", device: "جهاز", disconnect: "فصل التطبيق", confirmTitle: "هل تريد فصل التطبيق؟", confirmBody: "سيتم إبطال رموز الوصول والتجديد وإلغاء رموز التفويض المعلقة لهذا التطبيق في حسابك. لن يتمكن التطبيق من الوصول إلى حساب الطرفية بعد ذلك.", cancel: "إلغاء", confirm: "تأكيد الفصل", disconnecting: "جارٍ الفصل…", loadError: "تعذر تحميل التطبيقات المتصلة", disconnectError: "تعذر فصل التطبيق", disconnected: "تم فصل التطبيق", securityTitle: "التحكم في الوصول بيدك", securityBody: "يؤثر الفصل على منح الوصول الخاصة بحسابك فقط، ولا يحذف تسجيل التطبيق العام أو يؤثر على حسابات المستخدمين الآخرين.", unknown: "تطبيق غير معروف", retry: "إعادة المحاولة" },
} satisfies Record<Locale, Record<string, string>>;

export function OAuthConnectionsManager({ locale }: { locale: Locale }) {
  const t = copy[locale];
  const [connections, setConnections] = useState<Connection[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [selected, setSelected] = useState<Connection | null>(null);
  const [disconnecting, setDisconnecting] = useState(false);

  const loadConnections = useCallback(async () => {
    setLoading(true); setLoadFailed(false);
    try {
      const response = await fetch("/api/v1/oauth/connections", { cache: "no-store" });
      const body = await response.json().catch(() => []);
      if (!response.ok) throw new Error((body as { error?: string }).error || t.loadError);
      setConnections(Array.isArray(body) ? body as Connection[] : []);
    } catch { setLoadFailed(true); toast.error(t.loadError); }
    finally { setLoading(false); }
  }, [t.loadError]);

  useEffect(() => {
    const timer = window.setTimeout(() => void loadConnections(), 0);
    return () => window.clearTimeout(timer);
  }, [loadConnections]);

  async function disconnect() {
    if (!selected) return;
    setDisconnecting(true);
    try {
      const response = await fetch(`/api/v1/oauth/connections/${encodeURIComponent(selected.client_id)}`, { method: "DELETE" });
      if (!response.ok) { const body = await response.json().catch(() => ({})) as { error?: string }; throw new Error(body.error || t.disconnectError); }
      setConnections((items) => items.filter((item) => item.client_id !== selected.client_id));
      setSelected(null); toast.success(t.disconnected);
    } catch (error) { toast.error(t.disconnectError, { description: error instanceof Error ? error.message : undefined }); }
    finally { setDisconnecting(false); }
  }

  return (
    <div className="space-y-5" dir={locale === "ar" ? "rtl" : "ltr"}>
      <Card>
        <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3 space-y-0">
          <div className="space-y-1.5">
            <div className="flex items-center gap-2"><PlugZap className="size-5 text-primary" /><CardTitle>{t.title}</CardTitle></div>
            <CardDescription className="max-w-2xl leading-6">{t.description}</CardDescription>
          </div>
          <Button variant="outline" size="sm" onClick={() => void loadConnections()} disabled={loading} className="gap-2">
            {loading ? <LoaderCircle className="size-4 animate-spin" /> : <RefreshCw className="size-4" />} {t.refresh}
          </Button>
        </CardHeader>
        <CardContent className="space-y-3">
          {loading ? <div className="flex min-h-36 items-center justify-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-4 animate-spin" />{t.loading}</div> : loadFailed ? <div className="flex min-h-36 flex-col items-center justify-center gap-3 text-center"><p className="text-sm text-muted-foreground">{t.loadError}</p><Button variant="outline" onClick={() => void loadConnections()}>{t.retry}</Button></div> : connections.length === 0 ? <div className="flex min-h-44 flex-col items-center justify-center gap-2 rounded-xl border border-dashed px-4 text-center"><div className="grid size-11 place-items-center rounded-full bg-muted"><PlugZap className="size-5 text-muted-foreground" /></div><p className="font-medium">{t.empty}</p><p className="max-w-sm text-sm text-muted-foreground">{t.emptyHint}</p></div> : connections.map((connection) => (
            <div key={connection.client_id} className="flex flex-col gap-4 rounded-xl border p-4 sm:flex-row sm:items-center">
              <div className="grid size-11 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary"><ExternalLink className="size-5" /></div>
              <div className="min-w-0 flex-1 space-y-2">
                <div className="flex flex-wrap items-center gap-2"><h3 className="truncate font-semibold">{connection.client_name || t.unknown}</h3><Badge variant="secondary" className="gap-1 font-normal"><CheckCircle2 className="size-3" />{t.connected}</Badge></div>
                <p className="break-all font-mono text-xs text-muted-foreground">{connection.client_id}</p>
                <div className="flex flex-wrap gap-x-5 gap-y-2 text-xs text-muted-foreground"><span>{t.connectedAt}: {formatOAuthConnectionDate(connection.connected_at, locale)}</span><span className="inline-flex items-center gap-1"><Smartphone className="size-3.5" />{t.devices}: {connection.authorized_device_count} {t.device}</span></div>
              </div>
              <Button variant="outline" size="sm" className="shrink-0 gap-2 text-destructive hover:text-destructive" onClick={() => setSelected(connection)}><Unplug className="size-4" />{t.disconnect}</Button>
            </div>
          ))}
        </CardContent>
      </Card>
      <Card className="border-primary/20 bg-primary/[0.025]">
        <CardContent className="flex items-start gap-3 p-4"><ShieldCheck className="mt-0.5 size-5 shrink-0 text-primary" /><div className="space-y-1"><p className="text-sm font-semibold">{t.securityTitle}</p><p className="text-sm leading-6 text-muted-foreground">{t.securityBody}</p></div></CardContent>
      </Card>
      <Dialog open={selected !== null} onOpenChange={(open) => { if (!open && !disconnecting) setSelected(null); }}>
        <DialogContent dir={locale === "ar" ? "rtl" : "ltr"}>
          <DialogHeader><DialogTitle>{t.confirmTitle}</DialogTitle><DialogDescription className="leading-6">{t.confirmBody}</DialogDescription></DialogHeader>
          {selected && <div className="rounded-lg border bg-muted/40 p-3"><p className="font-semibold">{selected.client_name || t.unknown}</p><p className="mt-1 break-all font-mono text-xs text-muted-foreground">{selected.client_id}</p></div>}
          <DialogFooter><Button variant="outline" onClick={() => setSelected(null)} disabled={disconnecting}>{t.cancel}</Button><Button variant="destructive" onClick={() => void disconnect()} disabled={disconnecting} className="gap-2">{disconnecting && <LoaderCircle className="size-4 animate-spin" />}{disconnecting ? t.disconnecting : t.confirm}</Button></DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
