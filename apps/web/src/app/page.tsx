"use client";

import { type FormEvent, useEffect, useMemo, useState } from "react";
import {
  Activity, ArrowDownUp, ArrowUpRight, Bell, ChevronDown, Clock3,
  Command, Database, Folder, Globe2, KeyRound, LayoutDashboard,
  LifeBuoy, Monitor, Moon, Plus, Search, Server, Settings2, ShieldCheck,
  Sun, TerminalSquare,
} from "lucide-react";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import { TerminalWorkspace } from "@/components/terminal-workspace";
import { FileBrowser } from "@/components/file-browser";
import { SSHKeyManager } from "@/components/ssh-key-manager";
import { HostKeyManager } from "@/components/host-key-manager";
import { MCPTokenManager } from "@/components/mcp-token-manager";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card, CardContent, CardDescription, CardHeader, CardTitle,
} from "@/components/ui/card";
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import { Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarGroupContent, SidebarGroupLabel, SidebarHeader, SidebarInset, SidebarMenu, SidebarMenuBadge, SidebarMenuButton, SidebarMenuItem, SidebarProvider, SidebarSeparator, SidebarTrigger } from "@/components/ui/sidebar";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

type Host = {
  id: string;
  name: string;
  hostname: string;
  port: number;
  username: string;
  auth_type: "password" | "private_key" | "agent" | "vault_key";
  key_id?: string;
  jump_host_id?: string;
  notes: string;
  created_at: string;
  trusted_host_key_fingerprint?: string;
};

type SSHKeyOption = { id: string; name: string; key_type: string; fingerprint: string };
type SSHConfigEntry = { alias: string; hostname: string; port: number; username: string; identity_file?: string; proxy_jump?: string[] };
type Locale = "ar" | "en";
type Section = "overview" | "hosts" | "terminal" | "files" | "databases" | "monitoring" | "tunnels" | "recordings" | "keys" | "agents" | "audit" | "settings";

const copy = {
  en: {
    overview: "Overview", hosts: "Hosts", terminal: "Terminal", files: "Files", databases: "Databases",
    monitoring: "Monitoring", tunnels: "Port forwarding", recordings: "Recordings", keys: "SSH keys",
    agents: "AI agents & MCP", audit: "Audit log", settings: "Settings", workspace: "Workspace",
    subtitle: "Your infrastructure, connected.", welcome: "Infrastructure overview",
    search: "Search hosts, commands, files…", addHost: "Add host", import: "Import",
    savedHosts: "Saved hosts", hostDescription: "Your SSH connection inventory",
    name: "Name", endpoint: "Endpoint", user: "User", auth: "Authentication", created: "Added",
    noHosts: "No hosts saved yet", noHostsDesc: "Add an SSH host to start building your infrastructure workspace.",
    addFirst: "Add your first host", activeHosts: "Saved hosts", sessions: "Active sessions",
    services: "Workspace services", security: "Credential security", encrypted: "Encrypted at rest",
    recent: "Recent activity", noActivity: "Activity will appear here as you connect hosts and run sessions.",
    quick: "Quick actions", connect: "Connect to a host", browse: "Browse remote files", manageKeys: "Manage SSH keys",
    terminalTitle: "Terminal workspace", terminalDesc: "Choose a saved host to start an interactive SSH session.",
    chooseHost: "Select a host", selectPlaceholder: "Choose an SSH host", startTerminal: "Start terminal",
    comingSoon: "In the next build", comingDesc: "This workspace is being connected to the live SSH session engine. Saved hosts are ready.",
    module: "Workspace module", moduleDesc: "This area is part of the Momken Terminal workspace. Its live service will be enabled in the next implementation phase.",
    language: "العربية", appearance: "Toggle appearance", notifications: "Notifications",
    hostSaved: "SSH host saved", encryptedNotice: "Credentials are encrypted before storage.",
    hostName: "Host name", hostname: "Hostname or IP", port: "SSH port", username: "SSH username",
    authMethod: "Authentication method", password: "Password", privateKey: "Private key", agent: "SSH agent", vaultKey: "Saved SSH key", selectKey: "Select a saved key", noKeys: "No saved keys — create one in SSH Keys first",
    credential: "Credential", notes: "Notes", optional: "Optional", cancel: "Cancel", save: "Save host",
    jumpHost: "Connect through jump host", directConnection: "Direct connection", jumpHostHint: "Optional bastion host. The jump chain is limited to three hosts.",
    saving: "Saving…", required: "This field is required", saveError: "Could not save host",
    statusSaved: "Saved", noSearch: "No hosts match your search.", pro: "Infrastructure workspace",
    help: "Help & documentation", online: "API connected", offline: "API unavailable", local: "Local development",
    importConfig: "Import OpenSSH config", exportConfig: "Export OpenSSH config", configPlaceholder: "Paste your ~/.ssh/config here…", parseConfig: "Parse config", importing: "Importing…", importHosts: "Import hosts", configSecurity: "Only Host, HostName, Port, User, IdentityFile and ProxyJump are imported. ProxyCommand and Include are rejected; no shell commands are executed.", identityNote: "IdentityFile is imported as a reference only. Private key contents are never uploaded. Imported hosts use the server SSH agent; attach/configure an agent before connecting.", importedCount: "hosts imported",
  },
  ar: {
    overview: "نظرة عامة", hosts: "الخوادم", terminal: "الطرفية", files: "الملفات", databases: "قواعد البيانات",
    monitoring: "المراقبة", tunnels: "تحويل المنافذ", recordings: "التسجيلات", keys: "مفاتيح SSH",
    agents: "وكلاء الذكاء الاصطناعي وMCP", audit: "سجل التدقيق", settings: "الإعدادات", workspace: "مساحة العمل",
    subtitle: "بنيتك التحتية، في مساحة عمل واحدة.", welcome: "نظرة عامة على البنية التحتية",
    search: "ابحث عن خادم أو أمر أو ملف…", addHost: "إضافة خادم", import: "استيراد",
    savedHosts: "الخوادم المحفوظة", hostDescription: "قائمة اتصالات SSH الخاصة بك",
    name: "الاسم", endpoint: "العنوان", user: "المستخدم", auth: "المصادقة", created: "تاريخ الإضافة",
    noHosts: "لا توجد خوادم محفوظة بعد", noHostsDesc: "أضف خادم SSH لبدء إعداد مساحة عمل البنية التحتية.",
    addFirst: "أضف أول خادم", activeHosts: "الخوادم المحفوظة", sessions: "الجلسات النشطة",
    services: "خدمات مساحة العمل", security: "أمان بيانات الاعتماد", encrypted: "تشفير أثناء التخزين",
    recent: "النشاط الأخير", noActivity: "سيظهر النشاط هنا عند الاتصال بالخوادم وبدء الجلسات.",
    quick: "إجراءات سريعة", connect: "الاتصال بخادم", browse: "تصفح الملفات البعيدة", manageKeys: "إدارة مفاتيح SSH",
    terminalTitle: "مساحة الطرفية", terminalDesc: "اختر خادماً محفوظاً لبدء جلسة SSH تفاعلية.",
    chooseHost: "اختر خادماً", selectPlaceholder: "اختر خادم SSH", startTerminal: "بدء الطرفية",
    comingSoon: "في الإصدار القادم", comingDesc: "يجري ربط مساحة العمل بمحرك جلسات SSH المباشر. الخوادم المحفوظة جاهزة.",
    module: "وحدة مساحة العمل", moduleDesc: "هذه المنطقة جزء من مساحة Momken Terminal. سيتم تفعيل خدمتها الفعلية في مرحلة التطوير القادمة.",
    language: "English", appearance: "تغيير المظهر", notifications: "الإشعارات",
    hostSaved: "تم حفظ خادم SSH", encryptedNotice: "يتم تشفير بيانات الاعتماد قبل تخزينها.",
    hostName: "اسم الخادم", hostname: "اسم المضيف أو IP", port: "منفذ SSH", username: "اسم مستخدم SSH",
    authMethod: "طريقة المصادقة", password: "كلمة المرور", privateKey: "مفتاح خاص", agent: "وكيل SSH", vaultKey: "مفتاح محفوظ", selectKey: "اختر مفتاحاً محفوظاً", noKeys: "لا توجد مفاتيح محفوظة — أنشئ مفتاحاً من قسم مفاتيح SSH أولاً",
    credential: "بيانات الاعتماد", notes: "ملاحظات", optional: "اختياري", cancel: "إلغاء", save: "حفظ الخادم",
    jumpHost: "الاتصال عبر خادم وسيط", directConnection: "اتصال مباشر", jumpHostHint: "اختياري: خادم وسيط Bastion. الحد الأقصى لسلسلة القفز ثلاث خوادم.",
    saving: "جارٍ الحفظ…", required: "هذا الحقل مطلوب", saveError: "تعذر حفظ الخادم",
    statusSaved: "محفوظ", noSearch: "لا توجد خوادم تطابق البحث.", pro: "مساحة البنية التحتية",
    help: "المساعدة والتوثيق", online: "واجهة API متصلة", offline: "واجهة API غير متاحة", local: "بيئة تطوير محلية",
    importConfig: "استيراد إعدادات OpenSSH", exportConfig: "تصدير إعدادات OpenSSH", configPlaceholder: "الصق محتوى ~/.ssh/config هنا…", parseConfig: "تحليل الإعدادات", importing: "جارٍ الاستيراد…", importHosts: "استيراد الخوادم", configSecurity: "يتم استيراد Host وHostName وPort وUser وIdentityFile وProxyJump فقط. يتم رفض ProxyCommand وInclude ولا تُنفذ أي أوامر طرفية.", identityNote: "يتم استيراد مسار IdentityFile كمرجع فقط دون رفع المفتاح الخاص. تستخدم الخوادم المستوردة وكيل SSH الموجود على الخادم؛ يجب إعداده قبل الاتصال.", importedCount: "خوادم تم استيرادها",
  },
} satisfies Record<Locale, Record<string, string>>;

const navGroups: { label: string; items: { id: Section; icon: typeof LayoutDashboard; badge?: string }[] }[] = [
  { label: "WORKSPACE", items: [
    { id: "overview", icon: LayoutDashboard }, { id: "hosts", icon: Server },
    { id: "terminal", icon: TerminalSquare }, { id: "files", icon: Folder },
    { id: "databases", icon: Database },
  ]},
  { label: "OPERATIONS", items: [
    { id: "monitoring", icon: Activity }, { id: "tunnels", icon: ArrowDownUp },
    { id: "recordings", icon: Clock3 }, { id: "keys", icon: KeyRound },
  ]},
  { label: "AUTOMATION", items: [
    { id: "agents", icon: Command }, { id: "audit", icon: ShieldCheck },
  ]},
];

export default function Home() {
  const [locale, setLocale] = useState<Locale>("ar");
  const [section, setSection] = useState<Section>("overview");
  const [hosts, setHosts] = useState<Host[]>([]);
  const [sshKeys, setSSHKeys] = useState<SSHKeyOption[]>([]);
  const [selectedKeyID, setSelectedKeyID] = useState("");
  const [selectedJumpHostID, setSelectedJumpHostID] = useState("");
  const [loadingHosts, setLoadingHosts] = useState(true);
  const [query, setQuery] = useState("");
  const [showAddHost, setShowAddHost] = useState(false);
  const [showSSHConfig, setShowSSHConfig] = useState(false);
  const [sshConfigText, setSSHConfigText] = useState("");
  const [parsedSSHConfig, setParsedSSHConfig] = useState<SSHConfigEntry[]>([]);
  const [configBusy, setConfigBusy] = useState(false);
  const [authType, setAuthType] = useState<Host["auth_type"]>("password");
  const [savingHost, setSavingHost] = useState(false);
  const [hostError, setHostError] = useState("");
  const [apiOnline, setApiOnline] = useState(false);
  const { resolvedTheme, setTheme } = useTheme();
  const t = copy[locale];
  const isRTL = locale === "ar";

  useEffect(() => {
    let cancelled = false;
    fetch("/api/v1/keys", { cache: "no-store" })
      .then((response) => response.ok ? response.json() as Promise<SSHKeyOption[]> : [])
      .then((items) => { if (!cancelled) setSSHKeys(items); })
      .catch(() => { if (!cancelled) setSSHKeys([]); });
    fetch("/api/v1/hosts", { cache: "no-store" })
      .then((response) => {
        if (!response.ok) throw new Error("API unavailable");
        return response.json() as Promise<Host[]>;
      })
      .then((items) => {
        if (cancelled) return;
        setHosts(items);
        setApiOnline(true);
      })
      .catch(() => {
        if (!cancelled) {
          setHosts([]);
          setApiOnline(false);
        }
      })
      .finally(() => { if (!cancelled) setLoadingHosts(false); });
    return () => { cancelled = true; };
  }, []);

  const filteredHosts = useMemo(() => hosts.filter((host) =>
    (host.name + " " + host.hostname + " " + host.username).toLowerCase().includes(query.toLowerCase())
  ), [hosts, query]);

  const currentTitle = t[section] ?? t.overview;

  async function saveHost(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingHost(true);
    setHostError("");
    const form = new FormData(event.currentTarget);
    const payload = {
      name: String(form.get("name") ?? ""),
      hostname: String(form.get("hostname") ?? ""),
      port: Number(form.get("port") ?? 22),
      username: String(form.get("username") ?? ""),
      auth_type: authType,
      key_id: authType === "vault_key" ? selectedKeyID : "",
      jump_host_id: selectedJumpHostID,
      credential: authType === "agent" || authType === "vault_key" ? "" : String(form.get("credential") ?? ""),
      notes: String(form.get("notes") ?? ""),
    };
    try {
      const response = await fetch("/api/v1/hosts", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? t.saveError);
      setHosts((current) => [...current, result as Host]);
      setShowAddHost(false);
      setSelectedKeyID("");
      setSelectedJumpHostID("");
      setAuthType("password");
      toast.success(t.hostSaved, { description: t.encryptedNotice });
    } catch (error) {
      const message = error instanceof Error ? error.message : t.saveError;
      setHostError(message);
      toast.error(t.saveError, { description: message });
    } finally {
      setSavingHost(false);
    }
  }

  async function parseSSHConfig() {
    setConfigBusy(true);
    try {
      const response = await fetch("/api/v1/ssh-config/parse", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ config: sshConfigText }) });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "Could not parse SSH config");
      setParsedSSHConfig(result as SSHConfigEntry[]);
      if (!(result as SSHConfigEntry[]).length) toast.info("No host entries found");
    } catch (error) { toast.error(error instanceof Error ? error.message : "Could not parse SSH config"); setParsedSSHConfig([]); }
    finally { setConfigBusy(false); }
  }

  async function importSSHConfig() {
    setConfigBusy(true);
    const pending = [...parsedSSHConfig];
    const ids = new Map(hosts.map((host) => [host.name.toLowerCase(), host.id]));
    const imported: Host[] = [];
    try {
      while (pending.length) {
        let progressed = false;
        for (let i = pending.length - 1; i >= 0; i--) {
          const entry = pending[i];
          const jumpAlias = entry.proxy_jump?.[entry.proxy_jump.length - 1];
          const jumpID = jumpAlias ? ids.get(jumpAlias.toLowerCase()) : undefined;
          if (jumpAlias && !jumpID) continue;
          if (ids.has(entry.alias.toLowerCase())) { pending.splice(i, 1); progressed = true; continue; }
          const response = await fetch("/api/v1/hosts", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: entry.alias, hostname: entry.hostname, port: entry.port, username: entry.username, auth_type: "agent", jump_host_id: jumpID ?? "", credential: "", notes: entry.identity_file ? `Imported IdentityFile reference: ${entry.identity_file}` : "Imported from OpenSSH config" }) });
          const result = await response.json();
          if (!response.ok) throw new Error(`${entry.alias}: ${result.error ?? "Import failed"}`);
          const host = result as Host;
          ids.set(entry.alias.toLowerCase(), host.id); imported.push(host); pending.splice(i, 1); progressed = true;
        }
        if (!progressed) throw new Error("Could not resolve ProxyJump dependencies. Check aliases and circular references.");
      }
      setHosts((current) => [...current, ...imported]);
      setShowSSHConfig(false); setParsedSSHConfig([]); setSSHConfigText("");
      toast.success(`${imported.length} ${t.importedCount}`);
    } catch (error) { toast.error(error instanceof Error ? error.message : "Import failed", { description: `${imported.length} imported before the error.` }); setHosts((current) => [...current, ...imported]); }
    finally { setConfigBusy(false); }
  }

  async function exportSSHConfig() {
    try {
      const response = await fetch("/api/v1/ssh-config/export", { cache: "no-store" });
      if (!response.ok) throw new Error("Could not export SSH config");
      const blob = await response.blob(); const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a"); anchor.href = url; anchor.download = "momken-ssh-config"; anchor.click(); URL.revokeObjectURL(url);
    } catch (error) { toast.error(error instanceof Error ? error.message : "Export failed"); }
  }

  function navigate(next: Section) {
    setSection(next);
    setQuery("");
  }

  return (
    <div dir={isRTL ? "rtl" : "ltr"} className="min-h-svh bg-background text-foreground">
      <SidebarProvider defaultOpen>
        <Sidebar side={isRTL ? "right" : "left"} variant="inset" collapsible="icon" dir={isRTL ? "rtl" : "ltr"}>
          <SidebarHeader className="gap-4 p-4">
            <div className="flex items-center gap-2.5 px-1">
              <div className="grid size-9 place-items-center rounded-xl bg-primary text-primary-foreground shadow-sm">
                <TerminalSquare className="size-5" />
              </div>
              <div className="min-w-0 flex-1 group-data-[collapsible=icon]:hidden">
                <div className="text-base font-bold tracking-tight">momken<span className="text-primary">.</span></div>
                <div className="text-[10px] font-semibold tracking-[0.22em] text-muted-foreground">TERMINAL</div>
              </div>
            </div>
            <Button variant="outline" className="h-auto justify-start gap-2 px-2.5 py-2 group-data-[collapsible=icon]:justify-center">
              <span className="grid size-7 shrink-0 place-items-center rounded-md bg-muted text-xs font-bold">M</span>
              <span className="min-w-0 flex-1 text-start group-data-[collapsible=icon]:hidden">
                <span className="block text-xs font-semibold">{t.workspace}</span>
                <span className="block truncate text-[10px] text-muted-foreground">Momken infrastructure</span>
              </span>
              <ChevronDown className="size-4 text-muted-foreground group-data-[collapsible=icon]:hidden" />
            </Button>
          </SidebarHeader>
          <SidebarSeparator />
          <SidebarContent className="px-2 py-2">
            {navGroups.map((group) => (
              <SidebarGroup key={group.label} className="py-1">
                <SidebarGroupLabel className="text-[10px] tracking-[0.14em]">{locale === "ar" ? ({ WORKSPACE: "مساحة العمل", OPERATIONS: "العمليات", AUTOMATION: "الأتمتة" } as Record<string, string>)[group.label] : group.label}</SidebarGroupLabel>
                <SidebarGroupContent>
                  <SidebarMenu>
                    {group.items.map((item) => {
                      const Icon = item.icon;
                      return (
                        <SidebarMenuItem key={item.id}>
                          <SidebarMenuButton isActive={section === item.id} tooltip={t[item.id] ?? item.id} onClick={() => navigate(item.id)}>
                            <Icon />
                            <span>{t[item.id] ?? item.id}</span>
                          </SidebarMenuButton>
                          {item.id === "hosts" && hosts.length > 0 && <SidebarMenuBadge>{hosts.length}</SidebarMenuBadge>}
                        </SidebarMenuItem>
                      );
                    })}
                  </SidebarMenu>
                </SidebarGroupContent>
              </SidebarGroup>
            ))}
          </SidebarContent>
          <SidebarFooter className="gap-2 p-3">
            <div className="rounded-lg border bg-card p-3 group-data-[collapsible=icon]:hidden">
              <div className="mb-1 flex items-center gap-2 text-xs font-semibold"><ShieldCheck className="size-4 text-primary" />{t.pro}</div>
              <p className="text-[11px] leading-relaxed text-muted-foreground">{t.encryptedNotice}</p>
            </div>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton isActive={section === "settings"} onClick={() => navigate("settings")}>
                  <Settings2 /><span>{t.settings}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
              <SidebarMenuItem>
                <SidebarMenuButton>
                  <LifeBuoy /><span>{t.help}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
            <Separator />
            <div className="flex items-center gap-2 px-1 py-1 group-data-[collapsible=icon]:justify-center">
              <div className="grid size-8 shrink-0 place-items-center rounded-full bg-primary/10 text-xs font-semibold text-primary">BA</div>
              <div className="min-w-0 flex-1 group-data-[collapsible=icon]:hidden">
                <div className="truncate text-xs font-semibold">Momken Admin</div>
                <div className="truncate text-[10px] text-muted-foreground">admin@momken.com</div>
              </div>
              <Badge variant="secondary" className="group-data-[collapsible=icon]:hidden">DEV</Badge>
            </div>
          </SidebarFooter>
        </Sidebar>

        <SidebarInset className="min-h-svh bg-muted/30">
          <header className="sticky top-0 z-20 flex h-14 items-center justify-between gap-3 border-b bg-background/90 px-3 backdrop-blur-md md:px-6">
            <div className="flex min-w-0 items-center gap-3">
              <SidebarTrigger />
              <Separator orientation="vertical" className="h-5" />
              <div className="min-w-0">
                <div className="truncate text-xs text-muted-foreground">Momken / {t.workspace}</div>
                <div className="truncate text-sm font-semibold">{currentTitle}</div>
              </div>
            </div>
            <div className="flex items-center gap-1.5">
              <div className="relative hidden w-56 md:block">
                <Search className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t.search} className="h-8 ps-9 text-xs" />
              </div>
              <Tooltip>
                <TooltipTrigger render={<Button variant="ghost" size="icon" aria-label={t.notifications} />}>
                  <Bell className="size-4" />
                </TooltipTrigger>
                <TooltipContent>{t.notifications}</TooltipContent>
              </Tooltip>
              <Button variant="ghost" size="icon" aria-label={t.appearance} onClick={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}>
                {resolvedTheme === "dark" ? <Sun /> : <Moon />}
              </Button>
              <Button variant="outline" size="sm" onClick={() => setLocale(isRTL ? "en" : "ar")} className="gap-1.5">
                <Globe2 className="size-3.5" /><span>{t.language}</span>
              </Button>
            </div>
          </header>

          <main className="mx-auto flex w-full max-w-[1600px] flex-1 flex-col gap-5 p-4 md:gap-6 md:p-6 lg:p-8">
            <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
              <div className="space-y-1.5">
                <div className="flex items-center gap-2 text-xs text-muted-foreground">
                  <span className="size-2 rounded-full bg-emerald-500" />
                  {t.local}
                  <Badge variant={apiOnline ? "secondary" : "outline"} className="font-normal">{apiOnline ? t.online : t.offline}</Badge>
                </div>
                <h1 className="text-2xl font-bold tracking-tight md:text-3xl">{section === "overview" ? t.welcome : currentTitle}</h1>
                <p className="text-sm text-muted-foreground">{section === "overview" ? t.subtitle : currentTitle}</p>
              </div>
              <div className="flex gap-2">
                {section === "hosts" && <><Button variant="outline" onClick={() => void exportSSHConfig()}><ArrowDownUp data-icon="inline-start" />{t.exportConfig}</Button><Button variant="outline" onClick={() => { setSSHConfigText(""); setParsedSSHConfig([]); setShowSSHConfig(true); }}><ArrowDownUp data-icon="inline-start" />{t.import}</Button></>}
                <Button onClick={() => { setHostError(""); setShowAddHost(true); }}><Plus data-icon="inline-start" />{t.addHost}</Button>
              </div>
            </div>

            {section === "overview" ? (
              <>
                <section className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                  <MetricCard title={t.activeHosts} value={String(hosts.length)} note={t.savedHosts} icon={Server} />
                  <MetricCard title={t.sessions} value="—" note={t.comingSoon} icon={TerminalSquare} />
                  <MetricCard title={t.services} value="2" note="Web · API" icon={Monitor} />
                  <MetricCard title={t.security} value={t.encrypted} note="AES-256-GCM" icon={ShieldCheck} />
                </section>
                <section className="grid gap-4 xl:grid-cols-[minmax(0,1.65fr)_minmax(300px,1fr)]">
                  <Card>
                    <CardHeader className="flex-row items-center justify-between space-y-0">
                      <div className="space-y-1">
                        <CardTitle>{t.savedHosts}</CardTitle>
                        <CardDescription>{t.hostDescription}</CardDescription>
                      </div>
                      <Button variant="ghost" size="sm" onClick={() => navigate("hosts")}>{t.hosts}<ArrowUpRight data-icon="inline-end" /></Button>
                    </CardHeader>
                    <CardContent>
                      <HostsTable hosts={hosts.slice(0, 5)} loading={loadingHosts} locale={locale} />
                    </CardContent>
                  </Card>
                  <Card>
                    <CardHeader>
                      <CardTitle>{t.quick}</CardTitle>
                      <CardDescription>{t.subtitle}</CardDescription>
                    </CardHeader>
                    <CardContent className="grid gap-2">
                      <QuickAction icon={TerminalSquare} title={t.connect} desc={t.terminalDesc} onClick={() => navigate("terminal")} />
                      <QuickAction icon={Folder} title={t.browse} desc="SFTP" onClick={() => navigate("files")} />
                      <QuickAction icon={KeyRound} title={t.manageKeys} desc="OpenSSH" onClick={() => navigate("keys")} />
                    </CardContent>
                  </Card>
                </section>
                <Card>
                  <CardHeader>
                    <CardTitle>{t.recent}</CardTitle>
                    <CardDescription>{t.noActivity}</CardDescription>
                  </CardHeader>
                  <CardContent><div className="flex items-center gap-3 rounded-lg border border-dashed p-4 text-sm text-muted-foreground"><Clock3 className="size-4" />{t.noActivity}</div></CardContent>
                </Card>
              </>
            ) : section === "hosts" ? (
              <Card>
                <CardHeader className="flex-row items-center justify-between space-y-0">
                  <div className="space-y-1"><CardTitle>{t.savedHosts}</CardTitle><CardDescription>{t.hostDescription}</CardDescription></div>
                  <Badge variant="secondary">{hosts.length}</Badge>
                </CardHeader>
                <CardContent>
                  <HostsTable hosts={filteredHosts} loading={loadingHosts} locale={locale} emptyAction={() => setShowAddHost(true)} />
                  <div className="mt-5"><HostKeyManager hosts={filteredHosts.map((host) => ({ ...host, trusted_host_key_fingerprint: host.trusted_host_key_fingerprint }))} locale={locale} /></div>
                </CardContent>
              </Card>
            ) : section === "terminal" ? (
              <TerminalWorkspace hosts={hosts} locale={locale} onAddHost={() => setShowAddHost(true)} />
            ) : section === "files" ? (
              <FileBrowser hosts={hosts} locale={locale} />
            ) : section === "keys" ? (
              <SSHKeyManager locale={locale} />
            ) : section === "agents" ? (
              <MCPTokenManager locale={locale} />
            ) : (
              <Card className="flex min-h-[360px] flex-col items-center justify-center text-center">
                <CardContent className="flex max-w-md flex-col items-center gap-3 pt-10">
                  <div className="grid size-14 place-items-center rounded-2xl bg-primary/10 text-primary"><ModuleIcon section={section} /></div>
                  <Badge variant="outline">{t.module}</Badge>
                  <CardTitle className="text-xl">{currentTitle}</CardTitle>
                  <CardDescription>{t.moduleDesc}</CardDescription>
                  <Button variant="outline" onClick={() => navigate("overview")}>{t.overview}</Button>
                </CardContent>
              </Card>
            )}
            <footer className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t pt-4 text-xs text-muted-foreground">
              <span>© 2026 Momken Terminal</span>
              <span className="flex items-center gap-2"><span className="size-2 rounded-full bg-emerald-500" />{t.local} · v0.2.0</span>
            </footer>
          </main>
        </SidebarInset>
      </SidebarProvider>

      <Dialog open={showSSHConfig} onOpenChange={setShowSSHConfig}>
        <DialogContent className="max-h-[min(90vh,800px)] overflow-y-auto sm:max-w-2xl" dir={isRTL ? "rtl" : "ltr"}>
          <DialogHeader><DialogTitle>{t.importConfig}</DialogTitle><DialogDescription>{t.configSecurity}</DialogDescription></DialogHeader>
          <div className="space-y-3">
            <Textarea value={sshConfigText} onChange={(event) => { setSSHConfigText(event.target.value); setParsedSSHConfig([]); }} rows={12} placeholder={t.configPlaceholder} className="font-mono text-xs" />
            <p className="text-xs text-muted-foreground">{t.identityNote}</p>
            <div className="flex flex-wrap gap-2"><Button type="button" variant="outline" disabled={configBusy || !sshConfigText.trim()} onClick={() => void parseSSHConfig()}>{configBusy ? t.importing : t.parseConfig}</Button>{parsedSSHConfig.length > 0 && <Button type="button" disabled={configBusy} onClick={() => void importSSHConfig()}>{configBusy ? t.importing : `${t.importHosts} (${parsedSSHConfig.length})`}</Button>}</div>
            {parsedSSHConfig.length > 0 && <div className="max-h-56 overflow-y-auto rounded-md border"><Table><TableHeader><TableRow><TableHead>Host</TableHead><TableHead>Endpoint</TableHead><TableHead>User</TableHead><TableHead>ProxyJump</TableHead></TableRow></TableHeader><TableBody>{parsedSSHConfig.map((entry) => <TableRow key={entry.alias}><TableCell className="font-medium">{entry.alias}</TableCell><TableCell className="font-mono text-xs">{entry.hostname}:{entry.port}</TableCell><TableCell>{entry.username}</TableCell><TableCell>{entry.proxy_jump?.join(", ") ?? "—"}</TableCell></TableRow>)}</TableBody></Table></div>}
          </div>
          <DialogFooter><Button type="button" variant="outline" onClick={() => setShowSSHConfig(false)}>{t.cancel}</Button></DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={showAddHost} onOpenChange={setShowAddHost}>
        <DialogContent className="max-h-[min(90vh,760px)] overflow-y-auto sm:max-w-lg" dir={isRTL ? "rtl" : "ltr"}>
          <DialogHeader>
            <DialogTitle>{t.addHost}</DialogTitle>
            <DialogDescription>{t.encryptedNotice}</DialogDescription>
          </DialogHeader>
          <form onSubmit={saveHost} className="space-y-4">
            <FieldGroup>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field><FieldLabel htmlFor="host-name">{t.hostName}</FieldLabel><Input id="host-name" name="name" required maxLength={80} placeholder="production-api-01" /></Field>
                <Field><FieldLabel htmlFor="host-hostname">{t.hostname}</FieldLabel><Input id="host-hostname" name="hostname" required maxLength={255} placeholder="server.example.com" /></Field>
                <Field><FieldLabel htmlFor="host-port">{t.port}</FieldLabel><Input id="host-port" name="port" type="number" min="1" max="65535" defaultValue="22" required /></Field>
                <Field><FieldLabel htmlFor="host-username">{t.username}</FieldLabel><Input id="host-username" name="username" required maxLength={80} placeholder="ubuntu" /></Field>
              </div>
              <Field>
                <FieldLabel>{t.jumpHost}</FieldLabel>
                <Select value={selectedJumpHostID || "direct"} onValueChange={(value) => setSelectedJumpHostID(value === "direct" ? "" : value ?? "")}>
                  <SelectTrigger><SelectValue placeholder={t.directConnection} /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="direct">{t.directConnection}</SelectItem>
                    {hosts.map((host) => <SelectItem key={host.id} value={host.id}>{host.name} · {host.hostname}</SelectItem>)}
                  </SelectContent>
                </Select>
                <FieldDescription>{t.jumpHostHint}</FieldDescription>
              </Field>
              <Field>
                <FieldLabel>{t.authMethod}</FieldLabel>
                <Select value={authType} onValueChange={(value) => setAuthType(value as Host["auth_type"])}>
                  <SelectTrigger><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="password">{t.password}</SelectItem>
                    <SelectItem value="private_key">{t.privateKey}</SelectItem>
                    <SelectItem value="agent">{t.agent}</SelectItem>
                    <SelectItem value="vault_key">{t.vaultKey}</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              {authType === "vault_key" && <Field>
                <FieldLabel>{t.selectKey}</FieldLabel>
                <Select value={selectedKeyID} onValueChange={(value) => setSelectedKeyID(value ?? "")}>
                  <SelectTrigger><SelectValue placeholder={t.selectKey} /></SelectTrigger>
                  <SelectContent>
                    {sshKeys.map((key) => <SelectItem key={key.id} value={key.id}>{key.name} · {key.key_type}</SelectItem>)}
                  </SelectContent>
                </Select>
                {sshKeys.length === 0 && <FieldDescription>{t.noKeys}</FieldDescription>}
              </Field>}
              {authType !== "agent" && authType !== "vault_key" && <Field>
                <FieldLabel htmlFor="host-credential">{t.credential}</FieldLabel>
                {authType === "private_key"
                  ? <Textarea id="host-credential" name="credential" required rows={5} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" className="font-mono text-xs" />
                  : <Input id="host-credential" name="credential" type="password" required autoComplete="new-password" />}
                <FieldDescription>{t.encryptedNotice}</FieldDescription>
              </Field>}
              <Field>
                <FieldLabel htmlFor="host-notes">{t.notes} ({t.optional})</FieldLabel>
                <Textarea id="host-notes" name="notes" rows={2} />
              </Field>
              {hostError && <FieldError>{hostError}</FieldError>}
            </FieldGroup>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setShowAddHost(false)}>{t.cancel}</Button>
              <Button type="submit" disabled={savingHost || (authType === "vault_key" && !selectedKeyID)}>{savingHost ? t.saving : t.save}</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function MetricCard({ title, value, note, icon: Icon }: { title: string; value: string; note: string; icon: typeof Server }) {
  return (
    <Card size="sm">
      <CardHeader className="flex-row items-center justify-between space-y-0">
        <CardDescription>{title}</CardDescription>
        <div className="grid size-8 place-items-center rounded-lg bg-primary/10 text-primary"><Icon className="size-4" /></div>
      </CardHeader>
      <CardContent className="space-y-1">
        <div className="text-2xl font-bold tabular-nums tracking-tight">{value}</div>
        <p className="text-xs text-muted-foreground">{note}</p>
      </CardContent>
    </Card>
  );
}

function HostsTable({ hosts, loading, locale, emptyAction }: { hosts: Host[]; loading: boolean; locale: Locale; emptyAction?: () => void }) {
  const t = copy[locale];
  if (loading) return <div className="space-y-3">{[1, 2, 3].map((n) => <Skeleton key={n} className="h-12 w-full" />)}</div>;
  if (!hosts.length) return (
    <div className="flex flex-col items-center gap-3 py-10 text-center">
      <div className="grid size-12 place-items-center rounded-xl bg-muted"><Server className="size-5 text-muted-foreground" /></div>
      <div className="space-y-1"><p className="text-sm font-medium">{t.noHosts}</p><p className="max-w-sm text-xs text-muted-foreground">{t.noHostsDesc}</p></div>
      {emptyAction && <Button size="sm" onClick={emptyAction}><Plus data-icon="inline-start" />{t.addFirst}</Button>}
    </div>
  );
  return (
    <Table>
      <TableHeader><TableRow><TableHead>{t.name}</TableHead><TableHead>{t.endpoint}</TableHead><TableHead>{t.user}</TableHead><TableHead>{t.auth}</TableHead><TableHead>{t.created}</TableHead></TableRow></TableHeader>
      <TableBody>
        {hosts.map((host) => <TableRow key={host.id}>
          <TableCell className="font-medium">{host.name}</TableCell>
          <TableCell className="font-mono text-xs text-muted-foreground">{host.hostname}:{host.port}</TableCell>
          <TableCell>{host.username}</TableCell>
          <TableCell><Badge variant="secondary">{host.auth_type.replace("_", " ")}</Badge></TableCell>
          <TableCell className="text-xs text-muted-foreground">{new Date(host.created_at).toLocaleDateString(locale === "ar" ? "ar-YE" : "en-US")}</TableCell>
        </TableRow>)}
      </TableBody>
    </Table>
  );
}

function QuickAction({ icon: Icon, title, desc, onClick }: { icon: typeof TerminalSquare; title: string; desc: string; onClick: () => void }) {
  return (
    <Button variant="outline" className="h-auto w-full justify-start gap-3 px-3 py-3 text-start" onClick={onClick}>
      <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary"><Icon className="size-4" /></span>
      <span className="min-w-0 flex-1"><span className="block text-sm font-medium">{title}</span><span className="block text-xs text-muted-foreground">{desc}</span></span>
      <ArrowUpRight className="size-4 text-muted-foreground" />
    </Button>
  );
}

function ModuleIcon({ section }: { section: Section }) {
  const icons: Record<Section, typeof LayoutDashboard> = {
    overview: LayoutDashboard, hosts: Server, terminal: TerminalSquare, files: Folder,
    databases: Database, monitoring: Activity, tunnels: ArrowDownUp, recordings: Clock3,
    keys: KeyRound, agents: Command, audit: ShieldCheck, settings: Settings2,
  };
  const Icon = icons[section];
  return <Icon className="size-6" />;
}
