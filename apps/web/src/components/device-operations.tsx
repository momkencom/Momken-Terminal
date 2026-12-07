"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Activity, Boxes, Database, RefreshCw, Server, Cpu, HardDrive, MemoryStick, FileText, Play, Square, RotateCcw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Input } from "@/components/ui/input";
import { ConfirmActionDialog } from "@/components/confirm-action-dialog";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { toast } from "sonner";
import { isDatabaseContainer } from "@/lib/container-classification";

type Host = { id: string; name: string; connection_type?: "ssh" | "agent" | "hybrid"; agent_online?: boolean };
type Container = { id: string; image: string; name: string; status: string; ports: string };
type Process = { pid: number; user: string; cpu_percent: number; memory_percent: number; command: string };
type Snapshot = {
  collected_at: string;
  metrics: { hostname: string; os: string; kernel: string; uptime_seconds: number; load_1m: number; load_5m: number; load_15m: number; memory_total_bytes: number; memory_available_bytes: number; disk_total_bytes: number; disk_used_bytes: number; disk_available_bytes: number };
  processes: Process[];
  containers: Container[];
  warnings: string[];
};
type View = "device" | "docker" | "databases" | "processes";
type PendingAction = { container: Container; action: "start" | "stop" | "restart" } | null;

function bytes(value: number) {
  if (!Number.isFinite(value) || value < 0) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let size = value, unit = 0;
  while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++; }
  return `${size.toFixed(unit ? 1 : 0)} ${units[unit]}`;
}

export function DeviceOperations({
  hosts,
  locale,
  view,
  initialHostID = "",
  onBack,
  onNavigate,
}: {
  hosts: Host[];
  locale: "ar" | "en";
  view: View;
  initialHostID?: string;
  onBack?: () => void;
  onNavigate?: (view: View, hostID: string) => void;
}) {
  const ar = locale === "ar";
  const [hostID, setHostID] = useState(initialHostID || hosts[0]?.id || "");
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [pendingAction, setPendingAction] = useState<PendingAction>(null);
  const [actionBusy, setActionBusy] = useState(false);
  const [logsDialog, setLogsDialog] = useState<{ name: string; content: string } | null>(null);
  const [logsLoading, setLogsLoading] = useState(false);
  const selectedHost = hosts.find((host) => host.id === hostID);
  const refresh = useCallback(async () => {
    if (!hostID) { setSnapshot(null); return; }
    setLoading(true);
    setError("");
    try {
      const response = await fetch(`/api/v1/hosts/${encodeURIComponent(hostID)}/monitoring`, { cache: "no-store" });
      const body = await response.json().catch(() => ({})) as Snapshot & { error?: string };
      if (!response.ok) throw new Error(body.error || `HTTP ${response.status}`);
      setSnapshot(body);
    } catch (reason) {
      const message = reason instanceof Error ? reason.message : "Monitoring unavailable";
      setError(message);
      setSnapshot(null);
    } finally {
      setLoading(false);
    }
  }, [hostID]);

  useEffect(() => { void Promise.resolve().then(refresh); }, [refresh]);
  useEffect(() => {
    if (!hostID) return;
    const timer = window.setInterval(() => void refresh(), 15000);
    return () => window.clearInterval(timer);
  }, [hostID, refresh]);

  async function openContainerLogs(container: Container) {
    if (!hostID) return;
    setLogsLoading(true);
    try {
      const response = await fetch(`/api/v1/hosts/${encodeURIComponent(hostID)}/docker/${encodeURIComponent(container.id)}/logs?tail=120`, { cache: "no-store" });
      const body = await response.json().catch(() => ({})) as { logs?: string; error?: string };
      if (!response.ok) throw new Error(body.error || "Could not load container logs");
      setLogsDialog({ name: container.name, content: body.logs ?? "" });
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : "Could not load logs");
    } finally {
      setLogsLoading(false);
    }
  }

  async function confirmContainerAction() {
    if (!pendingAction || !hostID) return;
    setActionBusy(true);
    try {
      const response = await fetch(`/api/v1/hosts/${encodeURIComponent(hostID)}/docker/action`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ resource: pendingAction.container.id, action: pendingAction.action }),
      });
      const body = await response.json().catch(() => ({})) as { error?: string };
      if (!response.ok) throw new Error(body.error || "Docker action failed");
      toast.success(ar ? "تم تنفيذ إجراء الحاوية" : "Container action completed");
      setPendingAction(null);
      await refresh();
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : "Docker action failed");
    } finally {
      setActionBusy(false);
    }
  }

  const containers = useMemo(() => snapshot?.containers ?? [], [snapshot]);
  const databases = useMemo(() => containers.filter(isDatabaseContainer), [containers]);
  const processes = useMemo(() => (snapshot?.processes ?? []).filter((item) => `${item.pid} ${item.user} ${item.command}`.toLowerCase().includes(query.trim().toLowerCase())), [snapshot, query]);

  const title = {
    device: ar ? "نظرة عامة على الجهاز" : "Device overview",
    docker: ar ? "حاويات Docker" : "Docker containers",
    databases: ar ? "قواعد البيانات" : "Databases",
    processes: ar ? "العمليات النشطة" : "Active processes",
  }[view];
  const description = {
    device: ar ? "مؤشرات الجهاز وحالته في الوقت الفعلي" : "Live device health and resource metrics",
    docker: ar ? "حاويات الجهاز وصورها ومنافذها" : "Containers, images and published ports",
    databases: ar ? "قواعد البيانات المكتشفة من حاويات الجهاز" : "Database services detected from device containers",
    processes: ar ? "أعلى العمليات استهلاكاً للموارد" : "Processes using the most system resources",
  }[view];

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-3 rounded-2xl border bg-card p-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex min-w-0 items-center gap-3">
          {onBack && <Button size="icon" variant="outline" onClick={onBack} aria-label={ar ? "رجوع" : "Back"}>‹</Button>}
          <div className="min-w-0">
            <h2 className="text-lg font-semibold">{title}</h2>
            <p className="text-sm text-muted-foreground">{description}</p>
          </div>
        </div>
        <div className="flex w-full flex-wrap gap-2 sm:w-auto sm:justify-end">
          <div className="flex max-w-full items-center gap-1 overflow-x-auto">
            {(["device", "docker", "databases", "processes"] as const).filter((item) => item !== view).map((item) => <Button key={item} size="sm" variant="ghost" onClick={() => onNavigate?.(item, hostID)} disabled={!hostID}>{item === "device" ? (ar ? "نظرة عامة" : "Overview") : item === "docker" ? "Docker" : item === "databases" ? (ar ? "قواعد البيانات" : "Databases") : (ar ? "العمليات" : "Processes")}</Button>)}
          </div>
          <Select value={hostID} onValueChange={(value) => { setSnapshot(null); setHostID(value ?? ""); }}>
            <SelectTrigger className="min-w-0 flex-1 sm:w-64" aria-label={ar ? "الجهاز المحدد" : "Selected device"}>
              <SelectValue placeholder={ar ? "اختر الجهاز" : "Select device"} />
            </SelectTrigger>
            <SelectContent>
              {hosts.map((host) => <SelectItem key={host.id} value={host.id}>{host.name} · {host.connection_type === "hybrid" ? "SSH + Agent" : host.connection_type === "agent" ? "Agent" : "SSH"}</SelectItem>)}
            </SelectContent>
          </Select>
          <Button size="icon" variant="outline" onClick={() => void refresh()} disabled={!hostID || loading} aria-label={ar ? "تحديث" : "Refresh"}>
            <RefreshCw className={loading ? "size-4 animate-spin" : "size-4"} />
          </Button>
        </div>
      </div>

      {!hostID ? (
        <Card><CardContent className="p-8 text-center text-sm text-muted-foreground">{ar ? "أضف جهازاً أولاً لعرض بياناته." : "Add a device to view its data."}</CardContent></Card>
      ) : selectedHost?.connection_type === "agent" && !selectedHost.agent_online ? (
        <Card><CardContent className="flex flex-col items-center gap-2 p-8 text-center"><Server className="size-8 text-muted-foreground" /><p className="font-medium">{ar ? "الجهاز غير متصل" : "Device is offline"}</p><p className="text-sm text-muted-foreground">{ar ? "شغّل Agent على الجهاز لتحديث البيانات." : "Start the Agent on this device to refresh its data."}</p></CardContent></Card>
      ) : error ? (
        <Card><CardContent className="p-6"><p role="alert" className="text-sm text-destructive">{error}</p><p className="mt-2 text-xs text-muted-foreground">{ar ? "تأكد من اتصال الجهاز وصلاحيات القراءة." : "Check device connectivity and read permissions."}</p></CardContent></Card>
      ) : loading && !snapshot ? (
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">{[1,2,3,4].map((item) => <Skeleton key={item} className="h-28" />)}</div>
      ) : snapshot ? (
        <>
          {snapshot.warnings.length > 0 && <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-3 text-xs text-amber-700 dark:text-amber-300">{snapshot.warnings.join(" · ")}</div>}
          {view === "device" && (
            <>
              <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                {[
                  { label: ar ? "الذاكرة المستخدمة" : "Memory used", value: bytes(snapshot.metrics.memory_total_bytes - snapshot.metrics.memory_available_bytes), detail: `${bytes(snapshot.metrics.memory_total_bytes)} ${ar ? "الإجمالي" : "total"}`, icon: MemoryStick },
                  { label: ar ? "مساحة القرص" : "Disk usage", value: bytes(snapshot.metrics.disk_used_bytes), detail: `${bytes(snapshot.metrics.disk_total_bytes)} ${ar ? "الإجمالي" : "total"}`, icon: HardDrive },
                  { label: ar ? "حمل النظام" : "System load", value: snapshot.metrics.load_1m.toFixed(2), detail: `5m ${snapshot.metrics.load_5m.toFixed(2)} · 15m ${snapshot.metrics.load_15m.toFixed(2)}`, icon: Activity },
                  { label: ar ? "الحاويات" : "Containers", value: String(containers.length), detail: ar ? "حاويات Docker المكتشفة" : "Docker containers detected", icon: Boxes },
                ].map((item) => { const Icon = item.icon; return <Card key={item.label} className="shadow-none"><CardHeader className="flex-row items-center justify-between pb-2"><CardDescription>{item.label}</CardDescription><Icon className="size-4 text-muted-foreground" /></CardHeader><CardContent><p className="text-2xl font-semibold tabular-nums">{item.value}</p><p className="mt-1 truncate text-xs text-muted-foreground">{item.detail}</p></CardContent></Card>; })}
              </div>
              <Card className="shadow-none"><CardHeader><CardTitle>{snapshot.metrics.hostname}</CardTitle><CardDescription>{snapshot.metrics.os} · {snapshot.metrics.kernel}</CardDescription></CardHeader><CardContent className="grid gap-2 text-sm sm:grid-cols-2"><p>{ar ? "العمليات" : "Processes"}: <strong>{snapshot.processes.length}</strong></p><p>{ar ? "قواعد البيانات" : "Databases"}: <strong>{databases.length}</strong></p><p>{ar ? "آخر تحديث" : "Last update"}: <strong>{new Date(snapshot.collected_at).toLocaleString(ar ? "ar-YE" : "en-US")}</strong></p><p>{ar ? "مدة التشغيل" : "Uptime"}: <strong>{Math.floor(snapshot.metrics.uptime_seconds / 3600)} {ar ? "ساعة" : "hours"}</strong></p></CardContent></Card>
            </>
          )}
          {view === "docker" && (
            <Card className="shadow-none"><CardHeader><CardTitle className="flex items-center gap-2"><Boxes className="size-5" />{ar ? "الحاويات" : "Containers"} <Badge variant="outline">{containers.length}</Badge></CardTitle><CardDescription>{ar ? "عرض وإدارة الحاويات مع تأكيد قبل التشغيل أو الإيقاف أو إعادة التشغيل." : "Inspect and manage containers, with confirmation before start, stop or restart."}</CardDescription></CardHeader><CardContent className="space-y-2">{containers.length ? containers.map((item) => <div key={item.id} className="grid gap-3 rounded-xl border p-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"><div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><p className="truncate text-sm font-semibold">{item.name}</p><Badge variant={item.status.toLowerCase().includes("up") ? "secondary" : "outline"}>{item.status}</Badge></div><p className="truncate font-mono text-xs text-muted-foreground">{item.image}</p><p className="mt-1 break-all text-xs text-muted-foreground">{ar ? "المنافذ" : "Ports"}: {item.ports || "—"} · ID {item.id.slice(0,12)}</p></div><div className="flex flex-wrap gap-1"><Button size="sm" variant="outline" disabled={logsLoading} onClick={() => void openContainerLogs(item)}><FileText className="size-3.5" />{ar ? "السجلات" : "Logs"}</Button><Button size="sm" variant="outline" onClick={() => setPendingAction({ container: item, action: item.status.toLowerCase().includes("up") ? "restart" : "start" })}>{item.status.toLowerCase().includes("up") ? <RotateCcw className="size-3.5" /> : <Play className="size-3.5" />}{item.status.toLowerCase().includes("up") ? (ar ? "إعادة تشغيل" : "Restart") : (ar ? "تشغيل" : "Start")}</Button><Button size="sm" variant="ghost" className="text-destructive" onClick={() => setPendingAction({ container: item, action: "stop" })} disabled={!item.status.toLowerCase().includes("up")}><Square className="size-3.5" />{ar ? "إيقاف" : "Stop"}</Button></div></div>) : <p className="py-8 text-center text-sm text-muted-foreground">{ar ? "لا توجد حاويات Docker أو أن Docker غير متاح." : "No Docker containers found or Docker is unavailable."}</p>}</CardContent></Card>
          )}
          {view === "databases" && (
            <Card className="shadow-none"><CardHeader><CardTitle className="flex items-center gap-2"><Database className="size-5" />{ar ? "خدمات قواعد البيانات" : "Database services"} <Badge variant="outline">{databases.length}</Badge></CardTitle><CardDescription>{ar ? "يتم التعرف على قواعد البيانات من اسم الحاوية وصورتها؛ لن نعرض بيانات اعتماد أو نفتح جلسة SQL تلقائياً." : "Databases are identified from container names and images. Credentials are never exposed and no SQL session is opened automatically."}</CardDescription></CardHeader><CardContent className="space-y-2">{databases.length ? databases.map((item) => <div key={item.id} className="rounded-xl border p-3"><div className="flex flex-wrap items-center justify-between gap-2"><p className="font-semibold">{item.name}</p><Badge variant={item.status.toLowerCase().includes("up") ? "secondary" : "outline"}>{item.status}</Badge></div><p className="mt-1 font-mono text-xs text-muted-foreground">{item.image}</p><p className="mt-2 break-all text-xs text-muted-foreground">{ar ? "المنافذ المنشورة" : "Published ports"}: {item.ports || (ar ? "لا توجد" : "None")}</p><div className="mt-3 flex flex-wrap gap-2"><Button size="sm" variant="outline" onClick={() => void openContainerLogs(item)} disabled={logsLoading}><FileText className="size-3.5" />{ar ? "السجلات" : "Logs"}</Button><Button size="sm" variant="outline" onClick={() => setPendingAction({ container: item, action: item.status.toLowerCase().includes("up") ? "restart" : "start" })}>{item.status.toLowerCase().includes("up") ? <RotateCcw className="size-3.5" /> : <Play className="size-3.5" />}{item.status.toLowerCase().includes("up") ? (ar ? "إعادة تشغيل" : "Restart") : (ar ? "تشغيل" : "Start")}</Button><Button size="sm" variant="ghost" className="text-destructive" onClick={() => setPendingAction({ container: item, action: "stop" })} disabled={!item.status.toLowerCase().includes("up")}><Square className="size-3.5" />{ar ? "إيقاف" : "Stop"}</Button></div></div>) : <p className="py-8 text-center text-sm text-muted-foreground">{ar ? "لم يتم العثور على حاويات قواعد بيانات." : "No database containers were detected."}</p>}</CardContent></Card>
          )}
          {view === "processes" && (
            <Card className="shadow-none"><CardHeader><CardTitle className="flex items-center gap-2"><Cpu className="size-5" />{ar ? "العمليات النشطة" : "Active processes"} <Badge variant="outline">{processes.length}</Badge></CardTitle><CardDescription>{ar ? "قائمة مراقبة للعمليات الأعلى استهلاكاً للمعالج." : "Read-only view of the highest CPU-consuming processes."}</CardDescription><Input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={ar ? "ابحث بالاسم أو PID أو المستخدم" : "Search command, PID or user"} className="mt-2" /></CardHeader><CardContent className="space-y-2">{processes.length ? processes.map((item) => <div key={item.pid} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border p-3"><div className="min-w-0"><p className="break-all font-mono text-sm">{item.command}</p><p className="text-xs text-muted-foreground">PID {item.pid} · {item.user}</p></div><div className="flex gap-3 text-xs tabular-nums"><span>CPU {item.cpu_percent.toFixed(1)}%</span><span>RAM {item.memory_percent.toFixed(1)}%</span></div></div>) : <p className="py-8 text-center text-sm text-muted-foreground">{ar ? "لا توجد عمليات مطابقة." : "No matching processes."}</p>}</CardContent></Card>
          )}
        </>
      ) : null}
      <ConfirmActionDialog
        open={pendingAction !== null}
        onOpenChange={(open) => { if (!open && !actionBusy) setPendingAction(null); }}
        title={ar ? "تأكيد إجراء الحاوية" : "Confirm container action"}
        description={pendingAction ? (ar ? `هل تريد ${pendingAction.action === "stop" ? "إيقاف" : pendingAction.action === "restart" ? "إعادة تشغيل" : "تشغيل"} الحاوية ${pendingAction.container.name}؟ قد تتأثر الخدمات التي تعتمد عليها.` : `Are you sure you want to ${pendingAction.action} ${pendingAction.container.name}? Dependent services may be affected.`) : ""}
        cancelLabel={ar ? "إلغاء" : "Cancel"}
        confirmLabel={ar ? "تنفيذ" : "Confirm"}
        busy={actionBusy}
        onConfirm={() => void confirmContainerAction()}
      />
      <Dialog open={logsDialog !== null} onOpenChange={(open) => { if (!open) setLogsDialog(null); }}>
        <DialogContent className="max-h-[85dvh] overflow-hidden sm:max-w-3xl">
          <DialogHeader><DialogTitle>{ar ? "سجلات الحاوية" : "Container logs"} · {logsDialog?.name}</DialogTitle><DialogDescription>{ar ? "آخر 120 سطراً" : "Latest 120 lines"}</DialogDescription></DialogHeader>
          <pre className="max-h-[60dvh] overflow-auto rounded-lg bg-muted p-3 text-xs leading-5" dir="ltr">{logsDialog?.content ?? ""}</pre>
          <DialogFooter><Button variant="outline" onClick={() => setLogsDialog(null)}>{ar ? "إغلاق" : "Close"}</Button></DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
