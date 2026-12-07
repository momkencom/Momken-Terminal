"use client";

import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import {
  Activity,
  ArrowUpLeft,
  ArrowUpRight,
  Cloud,
  KeyRound,
  Folder,
  Plus,
  Server,
  TerminalSquare,
  Wifi,
  WifiOff,
  Cpu,
  HardDrive,
  MemoryStick,
  Search,
  BellRing,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { getDashboardSummary } from "@/lib/dashboard-summary";
import { MonitoringHistoryCharts } from "@/components/monitoring-history-charts";
import { filterMonitoringRows } from "@/lib/monitoring-filters";
import { getMonitoringHosts, resolveMonitorHostID } from "@/lib/monitoring-selection";
import { getHostStatus } from "@/lib/host-status";
import { buildJobSecretRefs, getJobEligibleSecrets, type JobSecret } from "@/lib/job-secret-bindings";

type Host = {
  id: string;
  name: string;
  hostname: string;
  port: number;
  username: string;
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
  created_at: string;
};

type MonitoringSnapshot = {
  collected_at: string;
  metrics: { hostname: string; os: string; kernel: string; uptime_seconds: number; load_1m: number; load_5m: number; load_15m: number; memory_total_bytes: number; memory_available_bytes: number; disk_total_bytes: number; disk_used_bytes: number; disk_available_bytes: number };
  processes: { pid: number; user: string; cpu_percent: number; memory_percent: number; command: string }[];
  containers: { id: string; image: string; name: string; status: string; ports: string }[];
  services: { unit: string; active: string; sub: string; description: string }[];
  warnings: string[];
};
function formatBytes(value: number) { if (!Number.isFinite(value) || value < 0) return "—"; const units = ["B", "KB", "MB", "GB", "TB"]; let size = value; let unit = 0; while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++; } return `${size.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`; }
function formatUptime(seconds: number, ar: boolean) { const days = Math.floor(seconds / 86400); const hours = Math.floor((seconds % 86400) / 3600); return ar ? `${days} يوم، ${hours} ساعة` : `${days}d ${hours}h`; }

type BackgroundJob = { id: string; host_id: string; command: string; status: string; output?: string; exit_code: number; error?: string; started_at: string; finished_at?: string | null };
type MonitoringHistoryPoint = { collected_at: string; metrics: MonitoringSnapshot["metrics"] };
type ResourceAlert = { id: number; key: string; metric: string; severity: string; value: number; threshold: number; message: string; status: "active" | "resolved"; first_seen_at: string; last_seen_at: string; resolved_at?: string | null };

type Props = {
  hosts: Host[];
  loading: boolean;
  online: boolean;
  locale: "ar" | "en";
  onNavigate: (section: "hosts" | "terminal" | "files" | "agents" | "connect") => void;
  onAddHost: () => void;
};

export function InfrastructureDashboard({
  hosts,
  loading,
  online,
  locale,
  onNavigate,
  onAddHost,
}: Props) {
  const ar = locale === "ar";
  const summary = getDashboardSummary(hosts);
  const monitoringHosts = getMonitoringHosts(hosts);
  const [monitorHostID, setMonitorHostID] = useState("");
  const activeMonitorHostID = resolveMonitorHostID(monitoringHosts, monitorHostID);
  const [eventsConnected, setEventsConnected] = useState(false);
  const previousJobStates = useRef<Record<string, string>>({});
  const previousAlertKeys = useRef<Set<string> | null>(null);
  const previousServiceStates = useRef<Record<string, string>>({});
  const [monitoring, setMonitoring] = useState<MonitoringSnapshot | null>(null);
  const [monitorError, setMonitorError] = useState("");
  const [monitorLoading, setMonitorLoading] = useState(false);
  const [lastUpdated, setLastUpdated] = useState("");
  const [jobs, setJobs] = useState<BackgroundJob[]>([]);
  const [jobCommand, setJobCommand] = useState("");
  const [jobEnvironment, setJobEnvironment] = useState("development");
  const [vaultSecrets, setVaultSecrets] = useState<JobSecret[]>([]);
  const [selectedJobSecrets, setSelectedJobSecrets] = useState<Record<string, string>>({});
  const [vaultSecretsError, setVaultSecretsError] = useState("");
  const eligibleJobSecrets = getJobEligibleSecrets(vaultSecrets, activeMonitorHostID, jobEnvironment);
  useEffect(() => { setSelectedJobSecrets({}); }, [activeMonitorHostID, jobEnvironment]);
  const [jobBusy, setJobBusy] = useState(false);
  const [jobsError, setJobsError] = useState("");
  const [history, setHistory] = useState<MonitoringHistoryPoint[]>([]);
  const [historyHostID, setHistoryHostID] = useState("");
  const [historyHours, setHistoryHours] = useState(24);
  const [historyError, setHistoryError] = useState("");
  const [alerts, setAlerts] = useState<ResourceAlert[]>([]);
  const [alertsHostID, setAlertsHostID] = useState("");
  const [alertsError, setAlertsError] = useState("");
  const [processQuery, setProcessQuery] = useState("");
  const [containerQuery, setContainerQuery] = useState("");
  const [serviceQuery, setServiceQuery] = useState("");
  useEffect(() => {
    let cancelled = false;
    void fetch("/api/v1/secrets", { cache: "no-store" }).then((response) => {
      if (!response.ok) throw new Error("Secrets Vault unavailable");
      return response.json() as Promise<JobSecret[]>;
    }).then((data) => { if (!cancelled) { setVaultSecrets(Array.isArray(data) ? data : []); setVaultSecretsError(""); } })
      .catch(() => { if (!cancelled) setVaultSecretsError(ar ? "تعذر تحميل بيانات الخزنة" : "Could not load Vault metadata"); });
    return () => { cancelled = true; };
  }, [ar]);

  useEffect(() => {
    let cancelled = false;
    const refreshJobs = async () => {
      try {
        const response = await fetch("/api/v1/jobs", { cache: "no-store" });
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const data = await response.json() as BackgroundJob[];
        if (!cancelled) { setJobs(data); setJobsError(""); }
      } catch (error) { if (!cancelled) setJobsError(error instanceof Error ? error.message : "Jobs unavailable"); }
    };
    void refreshJobs();
    const timer = window.setInterval(() => void refreshJobs(), 60000);
    return () => { cancelled = true; window.clearInterval(timer); };
  }, []);

  useEffect(() => {
    const source = new EventSource("/api/v1/events");
    source.onopen = () => setEventsConnected(true);
    source.onerror = () => setEventsConnected(false);
    source.addEventListener("dashboard.update", (raw) => {
      try {
        const payload = JSON.parse((raw as MessageEvent<string>).data) as {
          jobs: { id: string; status: string }[];
          alerts: { id: number; host_id: string; key: string; message: string; status: "active" | "resolved" }[];
          services: { host_id: string; services: { unit: string; active: string; sub: string; description: string }[] }[];
        };
        const nextJobStates = Object.fromEntries(payload.jobs.map((job) => [job.id, job.status]));
        for (const [id, status] of Object.entries(nextJobStates)) {
          const previous = previousJobStates.current[id];
          if (previous && previous !== status && status !== "running" && status !== "stopping") toast[status === "finished" ? "success" : "error"](ar ? "تم تحديث حالة مهمة خلفية" : "A background job changed state");
        }
        previousJobStates.current = nextJobStates;
        const activeKeys = new Set(payload.alerts.filter((alert) => alert.status === "active").map((alert) => alert.host_id + ":" + alert.key));
        if (previousAlertKeys.current) {
          for (const alert of payload.alerts) {
            const key = alert.host_id + ":" + alert.key;
            if (alert.status === "active" && !previousAlertKeys.current.has(key)) toast.warning(alert.message);
          }
        }
        previousAlertKeys.current = activeKeys;
        const selectedServices = payload.services.find((item) => item.host_id === activeMonitorHostID);
        if (selectedServices) {
          const nextStates = Object.fromEntries(selectedServices.services.map((service) => [service.unit, service.active + "/" + service.sub]));
          for (const [unit, state] of Object.entries(nextStates)) {
            const previous = previousServiceStates.current[unit];
            if (previous && previous !== state) toast.info(ar ? "تغيرت حالة إحدى الخدمات" : "A system service changed state");
          }
          previousServiceStates.current = nextStates;
          setMonitoring((current) => current ? { ...current, services: selectedServices.services } : current);
        }
        void fetch("/api/v1/jobs", { cache: "no-store" }).then((response) => response.ok ? response.json() as Promise<BackgroundJob[]> : Promise.reject(new Error("Jobs unavailable"))).then(setJobs).catch(() => undefined);
        if (activeMonitorHostID) void fetch("/api/v1/hosts/" + encodeURIComponent(activeMonitorHostID) + "/alerts", { cache: "no-store" }).then((response) => response.ok ? response.json() as Promise<ResourceAlert[]> : Promise.reject(new Error("Alerts unavailable"))).then((data) => { setAlerts(data); setAlertsHostID(activeMonitorHostID); }).catch(() => undefined);
      } catch {
        // Ignore malformed events; EventSource reconnects automatically.
      }
    });
    return () => { source.close(); setEventsConnected(false); };
  }, [ar, activeMonitorHostID]);
  async function startBackgroundJob() {
    if (!activeMonitorHostID || !jobCommand.trim() || jobBusy) return;
    setJobBusy(true); setJobsError("");
    try {
      const secretRefs = buildJobSecretRefs(selectedJobSecrets, eligibleJobSecrets);
      const response = await fetch("/api/v1/jobs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ host_id: activeMonitorHostID, command: jobCommand, timeout_seconds: 60, environment: jobEnvironment, secret_refs: secretRefs }) });
      const data = await response.json().catch(() => ({})) as { error?: string };
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      setJobCommand("");
      setSelectedJobSecrets({});
      const list = await fetch("/api/v1/jobs", { cache: "no-store" });
      if (list.ok) setJobs(await list.json() as BackgroundJob[]);
    } catch (error) { setJobsError(error instanceof Error ? error.message : "Could not start job"); }
    finally { setJobBusy(false); }
  }

  async function stopBackgroundJob(id: string) {
    try {
      const response = await fetch(`/api/v1/jobs/${encodeURIComponent(id)}/stop`, { method: "POST" });
      const data = await response.json().catch(() => ({})) as { error?: string };
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      setJobs((current) => current.map((job) => job.id === id ? { ...job, status: "stopping" } : job));
    } catch (error) { setJobsError(error instanceof Error ? error.message : "Could not stop job"); }
  }

  useEffect(() => {
    if (!activeMonitorHostID) return;
    let cancelled = false;
    let busy = false;
    const refreshHistory = async () => {
      if (busy) return;
      busy = true;
      try {
        const response = await fetch(`/api/v1/hosts/${encodeURIComponent(activeMonitorHostID)}/monitoring/history?hours=${historyHours}`, { cache: "no-store" });
        if (!response.ok) { const body = await response.json().catch(() => ({})) as { error?: string }; throw new Error(body.error || `HTTP ${response.status}`); }
        const data = await response.json() as MonitoringHistoryPoint[];
        if (!cancelled) { setHistory(data); setHistoryHostID(activeMonitorHostID); setHistoryError(""); }
      } catch (error) { if (!cancelled) setHistoryError(error instanceof Error ? error.message : "History unavailable"); }
      finally { busy = false; }
    };
    void refreshHistory();
    const timer = window.setInterval(() => void refreshHistory(), 60000);
    return () => { cancelled = true; window.clearInterval(timer); };
  }, [activeMonitorHostID, historyHours]);

  useEffect(() => {
    if (!activeMonitorHostID) return;
    let cancelled = false;
    const refreshAlerts = async () => {
      try {
        const response = await fetch(`/api/v1/hosts/${encodeURIComponent(activeMonitorHostID)}/alerts`, { cache: "no-store" });
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const data = await response.json() as ResourceAlert[];
        if (!cancelled) { setAlerts(data); setAlertsHostID(activeMonitorHostID); setAlertsError(""); }
      } catch (error) { if (!cancelled) setAlertsError(error instanceof Error ? error.message : "Alerts unavailable"); }
    };
    void refreshAlerts();
    const timer = window.setInterval(() => void refreshAlerts(), 60000);
    return () => { cancelled = true; window.clearInterval(timer); };
  }, [activeMonitorHostID]);

  useEffect(() => {
    if (!activeMonitorHostID) return;
    let cancelled = false; let busy = false;
    const refresh = async () => {
      if (busy) return; busy = true; setMonitorLoading(true);
      try {
        const response = await fetch(`/api/v1/hosts/${encodeURIComponent(activeMonitorHostID)}/monitoring`, { cache: "no-store" });
        if (!response.ok) { const body = await response.json().catch(() => ({})) as { error?: string }; throw new Error(body.error || `HTTP ${response.status}`); }
        const data = await response.json() as MonitoringSnapshot;
        if (!cancelled) { setMonitoring(data); setMonitorError(""); setLastUpdated(new Date().toLocaleTimeString()); }
      } catch (error) { if (!cancelled) setMonitorError(error instanceof Error ? error.message : "Monitoring unavailable"); }
      finally { busy = false; if (!cancelled) setMonitorLoading(false); }
    };
    void refresh(); const timer = window.setInterval(() => void refresh(), 15000);
    return () => { cancelled = true; window.clearInterval(timer); };
  }, [activeMonitorHostID]);
  const filteredProcesses = filterMonitoringRows(monitoring?.processes ?? [], processQuery, (item) => `${item.pid} ${item.user} ${item.command}`);
  const filteredContainers = filterMonitoringRows(monitoring?.containers ?? [], containerQuery, (item) => `${item.name} ${item.image} ${item.id} ${item.status} ${item.ports}`);
  const filteredServices = filterMonitoringRows(monitoring?.services ?? [], serviceQuery, (item) => `${item.unit} ${item.active} ${item.sub} ${item.description}`);
  const visibleHistory = historyHostID === activeMonitorHostID ? history : [];
  const visibleAlerts = alertsHostID === activeMonitorHostID ? alerts : [];
  const activeAlerts = visibleAlerts.filter((alert) => alert.status === "active");

  const metrics = [
    {
      label: ar ? "إجمالي الأجهزة" : "Total devices",
      value: summary.total,
      detail: ar ? "الأجهزة المسجلة في مساحة العمل" : "Registered in workspace",
      icon: Server,
      tone: "text-primary bg-primary/10",
    },
    {
      label: ar ? "اتصالات SSH" : "SSH connections",
      value: summary.ssh,
      detail: ar ? "اتصالات مباشرة محفوظة" : "Saved direct connections",
      icon: TerminalSquare,
      tone: "text-sky-600 bg-sky-500/10",
    },
    {
      label: ar ? "أجهزة Agent المتصلة" : "Online agents",
      value: summary.onlineAgents,
      detail: `${summary.agents} ${ar ? "أجهزة مسجلة" : "enrolled agents"}`,
      icon: Cloud,
      tone: "text-emerald-600 bg-emerald-500/10",
    },
    {
      label: ar ? "أجهزة Agent غير المتصلة" : "Offline agents",
      value: summary.offlineAgents,
      detail: ar ? "تحتاج إلى إعادة اتصال" : "Require reconnection",
      icon: Activity,
      tone: "text-amber-600 bg-amber-500/10",
    },
  ];

  return (
    <div className="space-y-5 sm:space-y-6" dir={ar ? "rtl" : "ltr"}>
      <section className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="outline" className="gap-1.5">
            <Activity className="size-3" />
            {ar ? "البنية التحتية" : "Infrastructure"}
          </Badge>
          <Badge variant={online ? "secondary" : "destructive"} className="gap-1.5">
            {online ? <Wifi className="size-3" /> : <WifiOff className="size-3" />}
            {online ? (ar ? "واجهة API متصلة" : "API connected") : (ar ? "واجهة API غير متاحة" : "API unavailable")}
          </Badge>
          <Badge variant={eventsConnected ? "secondary" : "outline"}>
            {eventsConnected ? (ar ? "التحديثات اللحظية متصلة" : "Live updates connected") : (ar ? "جارٍ الاتصال بالتحديثات" : "Connecting live updates")}
          </Badge>
        </div>
        {lastUpdated && (
          <span className="text-[11px] text-muted-foreground">
            {ar ? "آخر تحديث للموارد" : "Last resource update"} · {lastUpdated}
          </span>
        )}
      </section>

      <section aria-label={ar ? "مؤشرات مساحة العمل" : "Workspace metrics"} className="grid grid-cols-2 gap-2.5 sm:gap-3 xl:grid-cols-4">
        {metrics.map((metric) => {
          const Icon = metric.icon;
          return (
            <Card key={metric.label} className="gap-3 py-3 shadow-none sm:py-4">
              <CardHeader className="flex-row items-center justify-between gap-2 px-4">
                <CardDescription>{metric.label}</CardDescription>
                <span className={`grid size-9 place-items-center rounded-xl ${metric.tone}`}><Icon className="size-4" /></span>
              </CardHeader>
              <CardContent className="px-4">
                <div className="text-2xl font-semibold tracking-tight tabular-nums sm:text-3xl">
                  {loading ? <Skeleton className="h-9 w-16" /> : metric.value}
                </div>
                <p className="mt-1 text-xs text-muted-foreground">{metric.detail}</p>
              </CardContent>
            </Card>
          );
        })}
      </section>

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1.7fr)_minmax(280px,0.8fr)]">
        <Card className="gap-0 py-0 shadow-none">
          <CardHeader className="flex-row items-center justify-between border-b px-4 py-4 sm:px-5">
            <div className="space-y-1">
              <CardTitle>{ar ? "الأجهزة الأخيرة" : "Recent devices"}</CardTitle>
              <CardDescription>{ar ? "أحدث الأجهزة المسجلة في مساحة العمل" : "Latest devices registered in this workspace"}</CardDescription>
            </div>
            <Button variant="ghost" size="sm" onClick={() => onNavigate("hosts")}>
              {ar ? "عرض الكل" : "View all"}
              {ar ? <ArrowUpLeft data-icon="inline-end" /> : <ArrowUpRight data-icon="inline-end" />}
            </Button>
          </CardHeader>
          <CardContent className="p-0">
            {loading ? (
              <div className="space-y-3 p-5"><Skeleton className="h-10 w-full" /><Skeleton className="h-10 w-full" /><Skeleton className="h-10 w-full" /></div>
            ) : hosts.length === 0 ? (
              <div className="flex min-h-52 flex-col items-center justify-center gap-3 p-6 text-center">
                <span className="grid size-11 place-items-center rounded-xl bg-muted"><Server className="size-5 text-muted-foreground" /></span>
                <div className="space-y-1"><p className="text-sm font-medium">{ar ? "لا توجد أجهزة بعد" : "No devices yet"}</p><p className="text-xs text-muted-foreground">{ar ? "أضف أول خادم لبدء إدارة بنيتك التحتية." : "Add your first server to start managing your infrastructure."}</p></div>
                <Button size="sm" onClick={onAddHost}><Plus data-icon="inline-start" />{ar ? "إضافة خادم" : "Add server"}</Button>
              </div>
            ) : (
              <>
              <div className="divide-y px-4 md:hidden">
                {hosts.slice(0, 5).map((host) => {
                  const agent = host.connection_type === "agent";
                  const status = getHostStatus(host);
                  return (
                    <div key={host.id} className="flex items-center gap-3 py-3.5">
                      <span className="grid size-10 shrink-0 place-items-center rounded-xl border bg-muted/40">
                        {agent ? <Cloud className="size-4 text-muted-foreground" /> : <Server className="size-4 text-muted-foreground" />}
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-semibold">{host.name}</span>
                        <span className="mt-0.5 block truncate font-mono text-[10px] text-muted-foreground">
                          {agent ? "Outbound Agent" : `${host.hostname}:${host.port}`}
                        </span>
                      </span>
                      <span className="flex shrink-0 flex-col items-end gap-1">
                        <Badge variant={status === "online" ? "secondary" : "outline"} className="gap-1 text-[10px]">
                          {status !== "saved" && <span className={`size-1.5 rounded-full ${status === "online" ? "bg-emerald-500" : "bg-amber-500"}`} />}
                          {status === "online" ? (ar ? "متصل" : "Online") : status === "offline" ? (ar ? "غير متصل" : "Offline") : (ar ? "محفوظ" : "Saved")}
                        </Badge>
                        <span className="text-[10px] text-muted-foreground">{host.connection_type === "hybrid" ? "SSH + Agent" : agent ? "Agent" : "SSH"}</span>
                      </span>
                    </div>
                  );
                })}
              </div>
              <div className="hidden overflow-x-auto md:block">
                <Table>
                  <TableHeader><TableRow className="bg-muted/30 hover:bg-muted/30"><TableHead className="ps-5">{ar ? "الجهاز" : "Device"}</TableHead><TableHead>{ar ? "الاتصال" : "Connection"}</TableHead><TableHead>{ar ? "الحالة" : "Status"}</TableHead><TableHead className="pe-5">{ar ? "المستخدم" : "User"}</TableHead></TableRow></TableHeader>
                  <TableBody>
                    {hosts.slice(0, 5).map((host) => {
                      const agent = host.connection_type === "agent";
                      const status = getHostStatus(host);
                      return <TableRow key={host.id}>
                        <TableCell className="ps-5"><div className="flex min-w-40 items-center gap-3"><span className="grid size-8 shrink-0 place-items-center rounded-lg border bg-muted/40">{agent ? <Cloud className="size-4 text-muted-foreground" /> : <Server className="size-4 text-muted-foreground" />}</span><span className="min-w-0"><span className="block truncate text-sm font-medium">{host.name}</span><span className="block truncate font-mono text-[11px] text-muted-foreground">{agent ? "Outbound Agent" : `${host.hostname}:${host.port}`}</span></span></div></TableCell>
                        <TableCell><Badge variant="outline">{host.connection_type === "hybrid" ? "SSH + Agent" : agent ? "Agent" : "SSH"}</Badge></TableCell>
                        <TableCell><Badge variant={status === "online" ? "secondary" : "outline"} className="gap-1">{status !== "saved" && <span className={`size-1.5 rounded-full ${status === "online" ? "bg-emerald-500" : "bg-amber-500"}`} />}{status === "online" ? (ar ? "متصل" : "Online") : status === "offline" ? (ar ? "غير متصل" : "Offline") : (ar ? "محفوظ" : "Saved")}</Badge></TableCell>
                        <TableCell className="pe-5 text-sm text-muted-foreground">{host.username}</TableCell>
                      </TableRow>;
                    })}
                  </TableBody>
                </Table>
              </div>
              </>
            )}
          </CardContent>
        </Card>

        <Card className="gap-0 py-0 shadow-none">
          <CardHeader className="border-b px-4 py-4 sm:px-5">
            <CardTitle>{ar ? "الوصول السريع" : "Quick access"}</CardTitle>
            <CardDescription>{ar ? "انتقل مباشرة إلى أدوات الإدارة" : "Jump straight into management tools"}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-1 p-2">
            {[
              { id: "hosts" as const, icon: Server, title: ar ? "إدارة الأجهزة" : "Device management", desc: ar ? "Agent Connector وخوادم SSH/SFTP" : "Agent Connector and SSH/SFTP servers" },
              { id: "terminal" as const, icon: TerminalSquare, title: ar ? "الطرفية التفاعلية" : "Interactive terminal", desc: ar ? "جلسات SSH وAgent" : "SSH and Agent sessions" },
              { id: "files" as const, icon: Folder, title: ar ? "مدير الملفات" : "File manager", desc: ar ? "تصفح الملفات عن بُعد" : "Browse remote files" },
              { id: "connect" as const, icon: Cloud, title: ar ? "ربط جهاز عبر Agent" : "Connect an Agent device", desc: ar ? "كود تحقق واحد وربط تلقائي" : "One verification code, automatic enrollment" },
              { id: "agents" as const, icon: KeyRound, title: ar ? "وصول MCP" : "MCP access", desc: ar ? "إدارة الرموز والصلاحيات والموافقات" : "Manage tokens, scopes and approvals" },
            ].map((item, index) => {
              const Icon = item.icon;
              return <div key={item.id}>
                <button type="button" onClick={() => onNavigate(item.id)} className="flex w-full items-center gap-3 rounded-xl p-3 text-start transition-colors hover:bg-muted/70 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                  <span className="grid size-9 shrink-0 place-items-center rounded-lg border bg-background"><Icon className="size-4 text-muted-foreground" /></span>
                  <span className="min-w-0 flex-1"><span className="block text-sm font-medium">{item.title}</span><span className="block truncate text-xs text-muted-foreground">{item.desc}</span></span>
                  {ar ? <ArrowUpLeft className="size-4 text-muted-foreground" /> : <ArrowUpRight className="size-4 text-muted-foreground" />}
                </button>
                {index !== 4 && <Separator className="mx-3 w-auto" />}
              </div>;
            })}
          </CardContent>
        </Card>
      </div>

      <Card className="gap-3 py-4 shadow-none">
        <CardHeader className="px-4 sm:px-5">
          <div className="flex items-center gap-2"><Activity className="size-4 text-primary" /><CardTitle>{ar ? "حالة المنصة" : "Platform status"}</CardTitle></div>
          <CardDescription>{ar ? "حالة الاتصال الحالية للخدمات المعروفة" : "Current connectivity status of known services"}</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-3 px-4 sm:grid-cols-2 sm:px-5">
          <div className="flex items-center justify-between rounded-xl border p-3"><div className="flex items-center gap-3"><span className="grid size-8 place-items-center rounded-lg bg-muted"><Activity className="size-4" /></span><div><p className="text-sm font-medium">API</p><p className="text-xs text-muted-foreground">{ar ? "واجهة الخدمات" : "Application interface"}</p></div></div><Badge variant={online ? "secondary" : "destructive"}>{online ? (ar ? "متصل" : "Online") : (ar ? "غير متاح" : "Unavailable")}</Badge></div>
          <div className="flex items-center justify-between rounded-xl border p-3"><div className="flex items-center gap-3"><span className="grid size-8 place-items-center rounded-lg bg-muted"><Server className="size-4" /></span><div><p className="text-sm font-medium">{ar ? "قائمة الأجهزة" : "Device inventory"}</p><p className="text-xs text-muted-foreground">{ar ? "مصدر بيانات لوحة التحكم" : "Dashboard data source"}</p></div></div><Badge variant={online && !loading ? "secondary" : "outline"}>{online && !loading ? (ar ? "تم التحديث" : "Loaded") : (ar ? "بانتظار البيانات" : "Waiting")}</Badge></div>
        </CardContent>
      </Card>
      <Card className="gap-4 py-4 shadow-none">
        <CardHeader className="gap-3 px-4 sm:px-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-1"><div className="flex items-center gap-2"><Activity className="size-4 text-primary" /><CardTitle>{ar ? "مراقبة موارد الخادم" : "Server resource monitoring"}</CardTitle></div><CardDescription>{ar ? "قياسات مباشرة تتحدث تلقائياً كل 15 ثانية" : "Live measurements automatically refreshed every 15 seconds"}</CardDescription></div>
            <div className="flex items-center gap-2"><select aria-label={ar ? "اختر الخادم للمراقبة" : "Select server to monitor"} value={activeMonitorHostID} onChange={(event) => { setMonitorHostID(event.target.value); setMonitoring(null); }} className="h-9 max-w-48 rounded-lg border bg-background px-3 text-sm">{monitoringHosts.length === 0 && <option value="">{ar ? "لا توجد أجهزة مرتبطة" : "No connected devices"}</option>}{monitoringHosts.map((host) => <option key={host.id} value={host.id}>{host.name}</option>)}</select><select aria-label={ar ? "الفترة التاريخية" : "History range"} value={historyHours} onChange={(event) => setHistoryHours(Number(event.target.value))} className="h-9 rounded-lg border bg-background px-2 text-xs"><option value={1}>{ar ? "ساعة" : "1 hour"}</option><option value={6}>{ar ? "6 ساعات" : "6 hours"}</option><option value={24}>{ar ? "24 ساعة" : "24 hours"}</option><option value={168}>{ar ? "7 أيام" : "7 days"}</option></select><Badge variant={monitorError ? "destructive" : monitoring ? "secondary" : "outline"}>{monitorLoading ? (ar ? "جارٍ التحديث" : "Refreshing") : monitorError ? (ar ? "غير متاح" : "Unavailable") : monitoring ? (ar ? "مباشر" : "Live") : (ar ? "بانتظار البيانات" : "Waiting")}</Badge></div>
          </div>
          {lastUpdated && <p className="text-xs text-muted-foreground">{ar ? "آخر تحديث" : "Last update"}: {lastUpdated} · {ar ? "تحديث تلقائي 15 ثانية" : "15s auto refresh"}</p>}
          {monitorError && <p role="alert" className="text-sm text-destructive">{monitorError}</p>}
          {monitoring?.warnings.map((warning) => <p key={warning} className="text-xs text-amber-600">{warning}</p>)}
        </CardHeader>
        {monitoring && <CardContent className="space-y-5 px-4 sm:px-5">
          <section aria-label={ar ? "تنبيهات الموارد" : "Resource alerts"} className="rounded-xl border p-3">
            <div className="mb-2 flex items-center justify-between gap-2"><div className="flex items-center gap-2 text-sm font-semibold"><BellRing className="size-4" />{ar ? "تنبيهات الموارد" : "Resource alerts"}</div><Badge variant={activeAlerts.length ? "destructive" : "secondary"}>{activeAlerts.length} {ar ? "نشط" : "active"}</Badge></div>
            {alertsError && <p role="alert" className="text-xs text-destructive">{alertsError}</p>}
            {activeAlerts.length ? <div className="space-y-2">{activeAlerts.map((alert) => <div key={alert.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-destructive/5 px-3 py-2 text-sm"><span>{ar ? ({memory:"استهلاك الذاكرة مرتفع",disk:"مساحة القرص مرتفعة",load:"حمل النظام مرتفع"}[alert.key] ?? alert.message) : alert.message}</span><Badge variant="destructive">{alert.value.toFixed(1)}{alert.key === "load" ? "" : "%"} / {alert.threshold}{alert.key === "load" ? "" : "%"}</Badge></div>)}</div> : <p className="text-xs text-muted-foreground">{ar ? "لا توجد تنبيهات نشطة. يتم حفظ التنبيهات السابقة وحالات حلّها." : "No active alerts. Previous alerts and resolutions are retained."}</p>}
            {visibleAlerts.some((alert) => alert.status === "resolved") && <details className="pt-2"><summary className="cursor-pointer text-xs text-muted-foreground">{ar ? "عرض سجل التنبيهات المحلولة" : "Show resolved alert history"}</summary><div className="mt-2 space-y-1">{visibleAlerts.filter((alert) => alert.status === "resolved").slice(0,5).map((alert) => <div key={alert.id} className="flex flex-wrap justify-between gap-2 border-t py-2 text-xs text-muted-foreground"><span>{alert.message}</span><span>{alert.resolved_at ? new Date(alert.resolved_at).toLocaleString(ar ? "ar-YE" : "en-US") : "—"}</span></div>)}</div></details>}
            {visibleAlerts.some((alert) => alert.status === "resolved") && <details className="pt-2"><summary className="cursor-pointer text-xs text-muted-foreground">{ar ? "عرض سجل التنبيهات المحلولة" : "Show resolved alert history"}</summary><div className="mt-2 space-y-1">{visibleAlerts.filter((alert) => alert.status === "resolved").slice(0,5).map((alert) => <div key={alert.id} className="flex flex-wrap justify-between gap-2 border-t py-2 text-xs text-muted-foreground"><span>{alert.message}</span><span>{alert.resolved_at ? new Date(alert.resolved_at).toLocaleString(ar ? "ar-YE" : "en-US") : "—"}</span></div>)}</div></details>}
          </section>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            {[
              { label: ar ? "الذاكرة" : "Memory", icon: MemoryStick, value: formatBytes(monitoring.metrics.memory_total_bytes - monitoring.metrics.memory_available_bytes), detail: `${formatBytes(monitoring.metrics.memory_total_bytes)} ${ar ? "الإجمالي" : "total"}`, percent: monitoring.metrics.memory_total_bytes ? (monitoring.metrics.memory_total_bytes - monitoring.metrics.memory_available_bytes) / monitoring.metrics.memory_total_bytes * 100 : 0 },
              { label: ar ? "مساحة القرص" : "Disk usage", icon: HardDrive, value: formatBytes(monitoring.metrics.disk_used_bytes), detail: `${formatBytes(monitoring.metrics.disk_total_bytes)} ${ar ? "الإجمالي" : "total"}`, percent: monitoring.metrics.disk_total_bytes ? monitoring.metrics.disk_used_bytes / monitoring.metrics.disk_total_bytes * 100 : 0 },
              { label: ar ? "متوسط الحمل" : "Load average", icon: Activity, value: monitoring.metrics.load_1m.toFixed(2), detail: `5m ${monitoring.metrics.load_5m.toFixed(2)} · 15m ${monitoring.metrics.load_15m.toFixed(2)}`, percent: 0 },
              { label: ar ? "مدة التشغيل" : "Uptime", icon: Cpu, value: formatUptime(monitoring.metrics.uptime_seconds, ar), detail: `${monitoring.metrics.hostname} · ${monitoring.metrics.kernel}`, percent: 0 },
            ].map((item) => { const Icon = item.icon; return <div key={item.label} className="rounded-xl border p-3"><div className="flex items-center justify-between text-sm text-muted-foreground"><span>{item.label}</span><Icon className="size-4" /></div><p className="mt-2 text-xl font-semibold tabular-nums">{item.value}</p><p className="mt-1 truncate text-xs text-muted-foreground">{item.detail}</p>{item.percent > 0 && <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-muted"><div className="h-full rounded-full bg-primary" style={{ width: `${Math.min(100, item.percent)}%` }} /></div>}</div>; })}
          </div>
          <div className="grid gap-4 xl:grid-cols-2">
            <div className="min-w-0"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><h3 className="text-sm font-semibold">{ar ? "أعلى العمليات استهلاكاً للمعالج" : "Top CPU processes"}</h3><label className="relative"><Search className="absolute start-2 top-2.5 size-3.5 text-muted-foreground" /><input aria-label={ar ? "تصفية العمليات" : "Filter processes"} value={processQuery} onChange={(event) => setProcessQuery(event.target.value)} placeholder={ar ? "بحث عن عملية" : "Search processes"} className="h-9 w-44 rounded-lg border bg-background ps-8 pe-2 text-xs" /></label></div><div className="overflow-x-auto rounded-lg border"><Table><TableHeader><TableRow><TableHead>PID</TableHead><TableHead>{ar ? "العملية" : "Command"}</TableHead><TableHead>CPU</TableHead><TableHead>RAM</TableHead></TableRow></TableHeader><TableBody>{filteredProcesses.slice(0, 20).map((process) => <TableRow key={process.pid}><TableCell className="font-mono text-xs">{process.pid}</TableCell><TableCell className="max-w-44 text-xs"><details><summary className="cursor-pointer truncate">{process.command}</summary><p className="mt-1 break-all text-[11px] text-muted-foreground">{ar ? "المستخدم" : "User"}: {process.user} · PID {process.pid}</p></details></TableCell><TableCell className="tabular-nums">{process.cpu_percent.toFixed(1)}%</TableCell><TableCell className="tabular-nums">{process.memory_percent.toFixed(1)}%</TableCell></TableRow>)}{filteredProcesses.length === 0 && <TableRow><TableCell colSpan={4} className="text-center text-muted-foreground">{ar ? "لا توجد بيانات عمليات" : "No process data"}</TableCell></TableRow>}</TableBody></Table></div></div>
            <div className="min-w-0"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><h3 className="text-sm font-semibold">{ar ? "حاويات Docker" : "Docker containers"} <Badge variant="outline">{monitoring.containers.length}</Badge></h3><label className="relative"><Search className="absolute start-2 top-2.5 size-3.5 text-muted-foreground" /><input aria-label={ar ? "تصفية الحاويات" : "Filter containers"} value={containerQuery} onChange={(event) => setContainerQuery(event.target.value)} placeholder={ar ? "بحث عن حاوية" : "Search containers"} className="h-9 w-44 rounded-lg border bg-background ps-8 pe-2 text-xs" /></label></div><div className="overflow-x-auto rounded-lg border"><Table><TableHeader><TableRow><TableHead>{ar ? "الحاوية" : "Container"}</TableHead><TableHead>{ar ? "الحالة" : "Status"}</TableHead><TableHead>{ar ? "الصورة" : "Image"}</TableHead></TableRow></TableHeader><TableBody>{filteredContainers.slice(0, 30).map((container) => <TableRow key={container.id}><TableCell className="max-w-36 text-xs font-medium"><details><summary className="cursor-pointer truncate">{container.name}</summary><p className="mt-1 break-all text-[11px] text-muted-foreground">ID: {container.id} · Ports: {container.ports || "—"}</p></details></TableCell><TableCell><Badge variant={container.status.toLowerCase().includes("up") ? "secondary" : "outline"}>{container.status}</Badge></TableCell><TableCell className="max-w-32 truncate text-xs text-muted-foreground" title={container.image}>{container.image}</TableCell></TableRow>)}{filteredContainers.length === 0 && <TableRow><TableCell colSpan={3} className="text-center text-muted-foreground">{ar ? "لا توجد حاويات قيد التشغيل" : "No running containers"}</TableCell></TableRow>}</TableBody></Table></div></div>
          </div>
          <div><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><h3 className="text-sm font-semibold">{ar ? "خدمات systemd" : "systemd services"} <Badge variant="outline">{monitoring.services.length}</Badge></h3><label className="relative"><Search className="absolute start-2 top-2.5 size-3.5 text-muted-foreground" /><input aria-label={ar ? "تصفية الخدمات" : "Filter services"} value={serviceQuery} onChange={(event) => setServiceQuery(event.target.value)} placeholder={ar ? "بحث عن خدمة" : "Search services"} className="h-9 w-44 rounded-lg border bg-background ps-8 pe-2 text-xs" /></label></div><div className="flex flex-wrap gap-2">{filteredServices.slice(0, 40).map((service) => <details key={service.unit} className="max-w-full"><summary className="cursor-pointer list-none"><Badge variant={service.active === "active" ? "secondary" : "destructive"} className="max-w-full truncate">{service.unit}</Badge></summary><div className="mt-1 max-w-64 rounded-lg border bg-background p-2 text-xs"><p>{service.description || service.unit}</p><p className="text-muted-foreground">{service.active} / {service.sub}</p></div></details>)}{filteredServices.length === 0 && <p className="text-xs text-muted-foreground">{ar ? "لا توجد خدمات أو تعذر الوصول إلى systemd" : "No services found or systemd is unavailable"}</p>}</div></div>
        </CardContent>}
        {!monitoring && !monitorError && <CardContent className="px-4 sm:px-5"><Skeleton className="h-28 w-full" /></CardContent>}
      </Card>
      <div className="space-y-2">
        {historyError && <p role="alert" className="text-sm text-destructive">{historyError}</p>}
        <MonitoringHistoryCharts points={visibleHistory} locale={locale} hours={historyHours} />
      </div>
      <Card className="gap-4 py-4 shadow-none">
        <CardHeader className="px-4 sm:px-5"><div className="flex items-center gap-2"><TerminalSquare className="size-4 text-primary" /><CardTitle>{ar ? "المهام الخلفية وسجل التنفيذ" : "Background jobs & execution logs"}</CardTitle></div><CardDescription>{ar ? "بدء الأوامر ومتابعة حالتها ومخرجاتها وإيقافها" : "Start commands, track status and output, or stop running jobs"}</CardDescription></CardHeader>
        <CardContent className="space-y-4 px-4 sm:px-5">
          <div className="space-y-3">
            <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_180px]"><div className="space-y-2"><label htmlFor="background-job-command" className="text-sm font-medium">{ar ? "الأمر المراد تشغيله على الخادم المحدد أعلاه" : "Command to run on the selected server above"}</label><textarea id="background-job-command" value={jobCommand} onChange={(event) => setJobCommand(event.target.value)} rows={3} maxLength={16384} placeholder={ar ? "مثال: uptime && free -h" : "Example: uptime && free -h"} className="w-full resize-y rounded-lg border bg-background px-3 py-2 font-mono text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"/></div><div className="space-y-2"><label htmlFor="background-job-environment" className="text-sm font-medium">{ar ? "بيئة التنفيذ" : "Execution environment"}</label><select id="background-job-environment" value={jobEnvironment} onChange={(event) => { setJobEnvironment(event.target.value); setSelectedJobSecrets({}); }} className="h-10 w-full rounded-lg border bg-background px-3 text-sm"><option value="development">Development</option><option value="staging">Staging</option><option value="production">Production</option></select></div></div>
            <div className="rounded-xl border p-3"><div className="mb-2 flex items-center justify-between gap-2"><div className="flex items-center gap-2 text-sm font-medium"><KeyRound className="size-4"/>{ar ? "الأسرار المحقونة للمهمة" : "Secrets injected into this job"}</div><Badge variant="outline">{Object.keys(selectedJobSecrets).length}</Badge></div><p className="mb-3 text-xs text-muted-foreground">{ar ? "اختر الأسرار المسموح بها لهذا الجهاز والبيئة. القيم لا تُعرض أو تُرسل للمتصفح." : "Choose secrets permitted for this device and environment. Values are never sent to the browser."}</p>{vaultSecretsError ? <p role="alert" className="text-xs text-destructive">{vaultSecretsError}</p> : eligibleJobSecrets.length === 0 ? <p className="text-xs text-muted-foreground">{ar ? "لا توجد أسرار متاحة لهذا الجهاز والبيئة" : "No secrets available for this device and environment"}</p> : <div className="space-y-2">{eligibleJobSecrets.map((secret) => { const selected = Object.prototype.hasOwnProperty.call(selectedJobSecrets, secret.id); return <div key={secret.id} className="grid gap-2 rounded-lg bg-muted/30 p-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] sm:items-center"><label className="flex min-w-0 items-center gap-2 text-sm"><input type="checkbox" checked={selected} onChange={(event) => setSelectedJobSecrets((current) => { const next = { ...current }; if (event.target.checked) next[secret.id] = secret.name.toUpperCase().replace(/[^A-Z0-9_]/g, "_").replace(/^[^A-Z_]+/, "_"); else delete next[secret.id]; return next; })}/><span className="min-w-0 truncate font-mono">{secret.name}</span><Badge variant="outline">{secret.scope}</Badge></label>{selected && <input aria-label={`${secret.name} environment variable`} value={selectedJobSecrets[secret.id]} onChange={(event) => setSelectedJobSecrets((current) => ({ ...current, [secret.id]: event.target.value }))} placeholder="ENVIRONMENT_VARIABLE" className="h-9 min-w-0 rounded-md border bg-background px-2 font-mono text-xs"/>}</div>; })}</div>}</div>
            <div className="flex flex-wrap items-center justify-between gap-2"><p className="text-xs text-muted-foreground">{ar ? "مهلة التنفيذ القصوى 60 ثانية، وبحد أقصى 10 مهام نشطة" : "Maximum runtime 60 seconds; up to 10 active jobs"}</p><Button size="sm" onClick={() => void startBackgroundJob()} disabled={!activeMonitorHostID || !jobCommand.trim() || jobBusy || (Object.keys(selectedJobSecrets).length > 0 && !eligibleJobSecrets.length)}>{jobBusy ? (ar ? "جارٍ البدء…" : "Starting…") : (ar ? "بدء المهمة" : "Start job")}</Button></div>
          </div>
          {jobsError && <p role="alert" className="text-sm text-destructive">{jobsError}</p>}
          <div className="space-y-3">{jobs.length === 0 ? <div className="rounded-xl border border-dashed p-6 text-center text-sm text-muted-foreground">{ar ? "لا توجد مهام حديثة" : "No recent background jobs"}</div> : jobs.map((job) => <div key={job.id} className="min-w-0 rounded-xl border p-3"><div className="flex flex-wrap items-center justify-between gap-2"><div className="flex min-w-0 items-center gap-2"><Badge variant={job.status === "finished" ? "secondary" : job.status === "failed" ? "destructive" : "outline"}>{job.status}</Badge><span className="truncate font-mono text-xs text-muted-foreground">{job.id.slice(0, 12)}</span></div><div className="flex items-center gap-2">{job.status === "running" && <Button size="xs" variant="outline" onClick={() => void stopBackgroundJob(job.id)}>{ar ? "إيقاف" : "Stop"}</Button>}<span className="text-xs text-muted-foreground">{new Date(job.started_at).toLocaleTimeString()}</span></div></div><p className="mt-2 break-all font-mono text-xs">$ {job.command}</p>{job.output && <pre className="mt-2 max-h-48 overflow-auto whitespace-pre-wrap rounded-lg bg-muted/60 p-3 font-mono text-xs leading-5">{job.output}</pre>}{job.error && <p className="mt-2 break-words text-xs text-destructive">{job.error}</p>}{job.status === "finished" && <p className="mt-2 text-xs text-muted-foreground">{ar ? "رمز الخروج" : "Exit code"}: {job.exit_code}</p>}</div>)}</div>
        </CardContent>
      </Card>
    </div>
  );
}
