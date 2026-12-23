"use client";

import { type FormEvent, useEffect, useMemo, useState } from "react";
import {
  Activity,
  TerminalSquare,
  FolderOpen,
  Settings,
  Boxes,
  Database,
  ChevronDown,
  Cloud,
  Command,
  Globe2,
  Moon,
  Server,
  ShieldCheck,
  Sun,
  KeyRound,
  Variable,
} from "lucide-react";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import { MCPTokenManager } from "@/components/mcp-token-manager";
import { LocalMCPManager } from "@/components/local-mcp-manager";
import { ExternalMCPIntegrations } from "@/components/external-mcp-integrations";
import { OAuthConnectionsManager } from "@/components/oauth-connections-manager";
import { EmailDeliverySettings } from "@/components/email-delivery-settings";
import { AgentManager } from "@/components/agent-manager";
import { DeviceOverview } from "@/components/device-overview";
import { DeviceOperations } from "@/components/device-operations";
import { TerminalWorkspace } from "@/components/terminal-workspace";
import { FileBrowser } from "@/components/file-browser";
import { SecretsManager } from "@/components/secrets-manager";
import { WorkspacePageHeader } from "@/components/workspace-components";
import { isApiReachable } from "@/lib/api-health";
import { getProfileDisplayName, getProfileInitials } from "@/lib/profile";
import { shouldShowSunIcon, useHydrated } from "@/lib/theme-hydration";
import {
  filterWorkspaceItems,
  getWorkspaceSectionFromURL,
  workspaceRouteBySection,
  getWorkspaceItem,
  primaryWorkspaceSections,
} from "@/lib/workspace-navigation";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarSeparator,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { Textarea } from "@/components/ui/textarea";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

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
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
};

type SSHKeyOption = {
  id: string;
  name: string;
  key_type: string;
  fingerprint: string;
};
type SSHConfigEntry = {
  alias: string;
  hostname: string;
  port: number;
  username: string;
  identity_file?: string;
  proxy_jump?: string[];
};
type Locale = "ar" | "en";
type Section = "hosts" | "terminal" | "files" | "agents" | "device" | "docker" | "databases" | "processes" | "connect" | "secrets" | "environment" | "settings";

const copy = {
  en: {
    overview: "Overview",
    hosts: "Devices",
    terminal: "Terminal",
    files: "Files",
    databases: "Databases",
    monitoring: "Monitoring",
    tunnels: "Port forwarding",
    recordings: "Recordings",
    keys: "SSH keys",
    agents: "MCP access",
    secrets: "Secrets Vault",
    environment: "Environment Variables",
    agentConnect: "Connect Agent",
    device: "Device overview",
    docker: "Docker",
    processes: "Processes",
    audit: "Audit log",
    settings: "Settings",
    connectedApps: "Connected applications",
    workspace: "Workspace",
    subtitle: "Your infrastructure, connected.",
    welcome: "Infrastructure overview",
    search: "Search hosts, commands, files…",
    addHost: "Add host",
    import: "Import",
    savedHosts: "Saved hosts",
    hostDescription: "Devices with SSH, Agent, or both connection channels",
    name: "Name",
    endpoint: "Endpoint",
    user: "User",
    auth: "Authentication",
    created: "Added",
    noHosts: "No hosts saved yet",
    noHostsDesc:
      "Enroll a device with Connector Agent to manage it from this account.",
    addFirst: "Connect your first device",
    activeHosts: "Saved hosts",
    sessions: "Active sessions",
    services: "Workspace services",
    security: "Credential security",
    encrypted: "Encrypted at rest",
    recent: "Recent activity",
    noActivity:
      "Activity will appear here as you connect hosts and run sessions.",
    quick: "Quick actions",
    connect: "Connect to a host",
    browse: "Browse remote files",
    manageKeys: "Manage SSH keys",
    terminalTitle: "Terminal workspace",
    terminalDesc: "Choose a saved host to start an interactive SSH session.",
    chooseHost: "Select a host",
    selectPlaceholder: "Choose an SSH host",
    startTerminal: "Start terminal",
    comingSoon: "In the next build",
    comingDesc:
      "This workspace is being connected to the live SSH session engine. Saved hosts are ready.",
    module: "Workspace module",
    moduleDesc:
      "This area is part of the Momken Terminal workspace. Its live service will be enabled in the next implementation phase.",
    language: "العربية",
    appearance: "Toggle appearance",
    notifications: "Notifications",
    hostSaved: "SSH host saved",
    encryptedNotice: "Credentials are encrypted before storage.",
    hostName: "Host name",
    hostname: "Hostname or IP",
    port: "SSH port",
    username: "SSH username",
    authMethod: "Authentication method",
    password: "Password",
    privateKey: "Private key",
    agent: "SSH agent",
    vaultKey: "Saved SSH key",
    selectKey: "Select a saved key",
    noKeys: "No saved keys — create one in SSH Keys first",
    credential: "Credential",
    notes: "Notes",
    optional: "Optional",
    cancel: "Cancel",
    save: "Save host",
    jumpHost: "Connect through jump host",
    directConnection: "Direct connection",
    jumpHostHint:
      "Optional bastion host. The jump chain is limited to three hosts.",
    saving: "Saving…",
    required: "This field is required",
    saveError: "Could not save host",
    statusSaved: "Saved",
    noSearch: "No hosts match your search.",
    pro: "Infrastructure workspace",
    help: "Help & documentation",
    online: "API connected",
    offline: "API unavailable",
    local: "Local development",
    importConfig: "Import OpenSSH config",
    exportConfig: "Export OpenSSH config",
    configPlaceholder: "Paste your ~/.ssh/config here…",
    parseConfig: "Parse config",
    importing: "Importing…",
    importHosts: "Import hosts",
    configSecurity:
      "Only Host, HostName, Port, User, IdentityFile and ProxyJump are imported. ProxyCommand and Include are rejected; no shell commands are executed.",
    identityNote:
      "IdentityFile is imported as a reference only. Private key contents are never uploaded. Imported hosts use the server SSH agent; attach/configure an agent before connecting.",
    importedCount: "hosts imported",
  },
  ar: {
    overview: "نظرة عامة",
    hosts: "الأجهزة",
    terminal: "الطرفية",
    files: "الملفات",
    databases: "قواعد البيانات",
    monitoring: "المراقبة",
    tunnels: "تحويل المنافذ",
    recordings: "التسجيلات",
    keys: "مفاتيح SSH",
    agents: "وصول MCP",
    secrets: "خزنة الأسرار",
    environment: "متغيرات البيئة",
    agentConnect: "ربط Agent",
    device: "نظرة عامة على الجهاز",
    docker: "حاويات Docker",
    processes: "العمليات النشطة",
    audit: "سجل التدقيق",
    settings: "الإعدادات",
    connectedApps: "التطبيقات المتصلة",
    workspace: "مساحة العمل",
    subtitle: "بنيتك التحتية، في مساحة عمل واحدة.",
    welcome: "نظرة عامة على البنية التحتية",
    search: "ابحث عن خادم أو أمر أو ملف…",
    addHost: "إضافة خادم",
    import: "استيراد",
    savedHosts: "الخوادم المحفوظة",
    hostDescription: "الأجهزة المرتبطة عبر SSH أو Agent أو كليهما",
    name: "الاسم",
    endpoint: "العنوان",
    user: "المستخدم",
    auth: "المصادقة",
    created: "تاريخ الإضافة",
    noHosts: "لا توجد خوادم محفوظة بعد",
    noHostsDesc: "اربط جهازاً عبر Connector Agent لإدارته من هذا الحساب.",
    addFirst: "اربط جهازك الأول",
    activeHosts: "الخوادم المحفوظة",
    sessions: "الجلسات النشطة",
    services: "خدمات مساحة العمل",
    security: "أمان بيانات الاعتماد",
    encrypted: "تشفير أثناء التخزين",
    recent: "النشاط الأخير",
    noActivity: "سيظهر النشاط هنا عند الاتصال بالخوادم وبدء الجلسات.",
    quick: "إجراءات سريعة",
    connect: "الاتصال بخادم",
    browse: "تصفح الملفات البعيدة",
    manageKeys: "إدارة مفاتيح SSH",
    terminalTitle: "مساحة الطرفية",
    terminalDesc: "اختر خادماً محفوظاً لبدء جلسة SSH تفاعلية.",
    chooseHost: "اختر خادماً",
    selectPlaceholder: "اختر خادم SSH",
    startTerminal: "بدء الطرفية",
    comingSoon: "في الإصدار القادم",
    comingDesc:
      "يجري ربط مساحة العمل بمحرك جلسات SSH المباشر. الخوادم المحفوظة جاهزة.",
    module: "وحدة مساحة العمل",
    moduleDesc:
      "هذه المنطقة جزء من مساحة Momken Terminal. سيتم تفعيل خدمتها الفعلية في مرحلة التطوير القادمة.",
    language: "English",
    appearance: "تغيير المظهر",
    notifications: "الإشعارات",
    hostSaved: "تم حفظ خادم SSH",
    encryptedNotice: "يتم تشفير بيانات الاعتماد قبل تخزينها.",
    hostName: "اسم الخادم",
    hostname: "اسم المضيف أو IP",
    port: "منفذ SSH",
    username: "اسم مستخدم SSH",
    authMethod: "طريقة المصادقة",
    password: "كلمة المرور",
    privateKey: "مفتاح خاص",
    agent: "وكيل SSH",
    vaultKey: "مفتاح محفوظ",
    selectKey: "اختر مفتاحاً محفوظاً",
    noKeys: "لا توجد مفاتيح محفوظة — أنشئ مفتاحاً من قسم مفاتيح SSH أولاً",
    credential: "بيانات الاعتماد",
    notes: "ملاحظات",
    optional: "اختياري",
    cancel: "إلغاء",
    save: "حفظ الخادم",
    jumpHost: "الاتصال عبر خادم وسيط",
    directConnection: "اتصال مباشر",
    jumpHostHint:
      "اختياري: خادم وسيط Bastion. الحد الأقصى لسلسلة القفز ثلاث خوادم.",
    saving: "جارٍ الحفظ…",
    required: "هذا الحقل مطلوب",
    saveError: "تعذر حفظ الخادم",
    statusSaved: "محفوظ",
    noSearch: "لا توجد خوادم تطابق البحث.",
    pro: "مساحة البنية التحتية",
    help: "المساعدة والتوثيق",
    online: "واجهة API متصلة",
    offline: "واجهة API غير متاحة",
    local: "بيئة تطوير محلية",
    importConfig: "استيراد إعدادات OpenSSH",
    exportConfig: "تصدير إعدادات OpenSSH",
    configPlaceholder: "الصق محتوى ~/.ssh/config هنا…",
    parseConfig: "تحليل الإعدادات",
    importing: "جارٍ الاستيراد…",
    importHosts: "استيراد الخوادم",
    configSecurity:
      "يتم استيراد Host وHostName وPort وUser وIdentityFile وProxyJump فقط. يتم رفض ProxyCommand وInclude ولا تُنفذ أي أوامر طرفية.",
    identityNote:
      "يتم استيراد مسار IdentityFile كمرجع فقط دون رفع المفتاح الخاص. تستخدم الخوادم المستوردة وكيل SSH الموجود على الخادم؛ يجب إعداده قبل الاتصال.",
    importedCount: "خوادم تم استيرادها",
  },
} satisfies Record<Locale, Record<string, string>>;

const navGroups: {
  label: string;
  items: { id: Section; icon: typeof Server }[];
}[] = [
  {
    label: "WORKSPACE",
    items: [
      { id: "connect", icon: Cloud },
      { id: "hosts", icon: Server },
      { id: "terminal", icon: TerminalSquare },
      { id: "files", icon: FolderOpen },
      { id: "agents", icon: Command },
    ],
  },
  {
    label: "SECURITY",
    items: [
      { id: "secrets", icon: KeyRound },
      { id: "environment", icon: Variable },
    ],
  },
  {
    label: "ACCOUNT",
    items: [{ id: "settings", icon: Settings }],
  },
  {
    label: "OPERATIONS",
    items: [
      { id: "device", icon: Activity },
      { id: "docker", icon: Boxes },
      { id: "databases", icon: Database },
      { id: "processes", icon: Activity },
    ],
  },
];

export default function Home() {
  const [locale, setLocale] = useState<Locale>("ar");
  const [section, setSection] = useState<Section>("connect");
  const [preferredDeviceHost, setPreferredDeviceHost] = useState("");
  const [agentHostToLink, setAgentHostToLink] = useState("");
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
  const [profile, setProfile] = useState<{ name: string; email: string }>({ name: "", email: "" });
  const { resolvedTheme, setTheme } = useTheme();
  const themeMounted = useHydrated();

  const t = copy[locale];
  const isRTL = locale === "ar";

  useEffect(() => {
    const syncSectionFromURL = () => {
      const deepLinkedSection = getWorkspaceSectionFromURL(window.location.pathname, window.location.search);
      setSection(deepLinkedSection ?? "connect");
    };
    const timer = window.setTimeout(syncSectionFromURL, 0);
    window.addEventListener("popstate", syncSectionFromURL);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("popstate", syncSectionFromURL);
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    fetch("/api/v1", { cache: "no-store" })
      .then((response) => {
        if (!cancelled) setApiOnline(isApiReachable(response.status));
      })
      .catch(() => {
        if (!cancelled) setApiOnline(false);
      });
    fetch("/api/v1/auth/me", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) {
          window.location.replace(
            "/login?next=" + encodeURIComponent(window.location.pathname + window.location.search),
          );
          return;
        }
        const current = await response.json() as { name?: string; email?: string };
        if (!cancelled) setProfile({ name: current.name ?? "", email: current.email ?? "" });
      })
      .catch(() => {
        window.location.replace("/login");
      });
    fetch("/api/v1/keys", { cache: "no-store" })
      .then((response) =>
        response.ok ? (response.json() as Promise<SSHKeyOption[]>) : [],
      )
      .then((items) => {
        if (!cancelled) setSSHKeys(items);
      })
      .catch(() => {
        if (!cancelled) setSSHKeys([]);
      });
    fetch("/api/v1/hosts", { cache: "no-store" })
      .then((response) => {
        if (!response.ok) throw new Error("API unavailable");
        return response.json() as Promise<Host[]>;
      })
      .then((items) => {
        if (cancelled) return;
        setHosts(items);
      })
      .catch(() => {
        if (!cancelled) setHosts([]);
      })
      .finally(() => {
        if (!cancelled) setLoadingHosts(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // One host row is one device identity; Agent and SSH are capabilities on that row.
  const agentHosts = hosts;
  const filteredHosts = useMemo(() => {
    const matches = new Set(
      filterWorkspaceItems(
        agentHosts.map((host) => ({
          id: host.id,
          label: host.name,
          keywords: [
            host.hostname,
            host.username,
            host.connection_type ?? "ssh",
          ],
        })),
        query,
      ).map((item) => item.id),
    );
    return agentHosts.filter((host) => matches.has(host.id));
  }, [agentHosts, query]);

  const currentTitle =
    getWorkspaceItem(
      [
        { id: "hosts", label: t.hosts },
        { id: "terminal", label: t.terminal },
        { id: "files", label: t.files },
        { id: "agents", label: t.agents },
        { id: "secrets", label: t.secrets },
        { id: "environment", label: t.environment },
        { id: "connect", label: t.agentConnect },
        { id: "device", label: t.device },
        { id: "docker", label: t.docker },
        { id: "databases", label: t.databases },
        { id: "processes", label: t.processes },
        { id: "settings", label: t.settings },
      ] satisfies { id: Section; label: string }[],
      section,
    )?.label ?? t.overview;

  const currentDescription: Record<Section, string> = locale === "ar"
    ? {
        connect: "اربط جهازاً عبر Connector Agent، وتابع حالة التسجيل والاتصال من مكان واحد.",
        hosts: t.hostDescription,
        terminal: "جلسة طرفية تفاعلية عبر اتصال SSH موثّق أو Agent متصل.",
        files: "تصفح الملفات البعيدة وإدارتها عبر اتصال موثّق بالجهاز.",
        agents: "إدارة وصول MCP والتكاملات المحلية وصلاحيات الأدوات المتاحة للوكلاء.",
        device: "حالة الجهاز المحدد وموارده وقنوات الاتصال المتاحة.",
        docker: "استعراض الحاويات وخدماتها وإجراءات التشغيل المصرّح بها.",
        databases: "استعراض خدمات قواعد البيانات المكتشفة عبر الحاويات؛ لا تتضمن هذه الصفحة محرر SQL.",
        processes: "قائمة قراءة فقط للعمليات النشطة على الجهاز المحدد.",
        secrets: "إدارة الأسرار مركزياً مع إظهار البيانات الوصفية دون كشف القيم المخزنة.",
        environment: "تنظيم متغيرات البيئة وربطها بنطاق الاستخدام المصرّح به.",
        settings: "إعدادات الحساب والبريد والتطبيقات المتصلة.",
      }
    : {
        connect: "Enroll a device with Connector Agent and track registration and connectivity in one place.",
        hosts: t.hostDescription,
        terminal: "Interactive shell sessions over verified SSH or an online Agent connection.",
        files: "Browse and manage remote files through a verified device connection.",
        agents: "Manage MCP access, local integrations and the tool permissions available to agents.",
        device: "Review the selected device, its resources and available connection channels.",
        docker: "Inspect containers and services, and perform explicitly authorized lifecycle actions.",
        databases: "Review database services discovered through containers; this is not a SQL editor.",
        processes: "A read-only inventory of active processes on the selected device.",
        secrets: "Manage secrets centrally while keeping stored values write-only in the interface.",
        environment: "Organize environment variables and bind them to their authorized scope.",
        settings: "Manage account, email delivery and connected application settings.",
      };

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
      credential:
        authType === "agent" || authType === "vault_key"
          ? ""
          : String(form.get("credential") ?? ""),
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
      setAgentHostToLink((result as Host).id);
      setSection("connect");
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
      const response = await fetch("/api/v1/ssh-config/parse", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ config: sshConfigText }),
      });
      const result = await response.json();
      if (!response.ok)
        throw new Error(result.error ?? "Could not parse SSH config");
      setParsedSSHConfig(result as SSHConfigEntry[]);
      if (!(result as SSHConfigEntry[]).length)
        toast.info("No host entries found");
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not parse SSH config",
      );
      setParsedSSHConfig([]);
    } finally {
      setConfigBusy(false);
    }
  }

  async function importSSHConfig() {
    setConfigBusy(true);
    const pending = [...parsedSSHConfig];
    const ids = new Map(
      hosts.map((host) => [host.name.toLowerCase(), host.id]),
    );
    const imported: Host[] = [];
    try {
      while (pending.length) {
        let progressed = false;
        for (let i = pending.length - 1; i >= 0; i--) {
          const entry = pending[i];
          const jumpAlias = entry.proxy_jump?.[entry.proxy_jump.length - 1];
          const jumpID = jumpAlias
            ? ids.get(jumpAlias.toLowerCase())
            : undefined;
          if (jumpAlias && !jumpID) continue;
          if (ids.has(entry.alias.toLowerCase())) {
            pending.splice(i, 1);
            progressed = true;
            continue;
          }
          const response = await fetch("/api/v1/hosts", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              name: entry.alias,
              hostname: entry.hostname,
              port: entry.port,
              username: entry.username,
              auth_type: "agent",
              jump_host_id: jumpID ?? "",
              credential: "",
              notes: entry.identity_file
                ? `Imported IdentityFile reference: ${entry.identity_file}`
                : "Imported from OpenSSH config",
            }),
          });
          const result = await response.json();
          if (!response.ok)
            throw new Error(
              `${entry.alias}: ${result.error ?? "Import failed"}`,
            );
          const host = result as Host;
          ids.set(entry.alias.toLowerCase(), host.id);
          imported.push(host);
          pending.splice(i, 1);
          progressed = true;
        }
        if (!progressed)
          throw new Error(
            "Could not resolve ProxyJump dependencies. Check aliases and circular references.",
          );
      }
      setHosts((current) => [...current, ...imported]);
      setShowSSHConfig(false);
      setParsedSSHConfig([]);
      setSSHConfigText("");
      toast.success(`${imported.length} ${t.importedCount}`);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Import failed", {
        description: `${imported.length} imported before the error.`,
      });
      setHosts((current) => [...current, ...imported]);
    } finally {
      setConfigBusy(false);
    }
  }


  function navigate(next: Section) {
    const url = new URL(window.location.href);
    url.pathname = workspaceRouteBySection[next];
    url.search = "";
    window.history.pushState({ section: next }, "", url);
    setSection(next);
    setQuery("");
  }

  return (
    <div
      dir={isRTL ? "rtl" : "ltr"}
      className="min-h-svh bg-background text-foreground selection:bg-primary/15"
    >
      <SidebarProvider defaultOpen>
        <Sidebar
          side={isRTL ? "right" : "left"}
          variant="sidebar"
          collapsible="icon"
          dir={isRTL ? "rtl" : "ltr"}
        >
          <SidebarHeader className="gap-5 p-5">
            <div className="flex items-center gap-2.5 px-1">
              <div className="grid size-10 place-items-center rounded-2xl bg-primary text-primary-foreground shadow-sm">
                <Cloud className="size-5" />
              </div>
              <div className="min-w-0 flex-1 group-data-[collapsible=icon]:hidden">
                <div className="text-base font-bold tracking-tight">
                  momken<span className="text-primary">.</span>
                </div>
                <div className="text-[10px] font-semibold tracking-[0.22em] text-muted-foreground">
                  INFRASTRUCTURE
                </div>
              </div>
            </div>
            <Button
              variant="outline"
              className="h-auto justify-start gap-2 px-2.5 py-2 group-data-[collapsible=icon]:justify-center"
            >
              <span className="grid size-7 shrink-0 place-items-center rounded-md bg-muted text-xs font-bold">
                M
              </span>
              <span className="min-w-0 flex-1 text-start group-data-[collapsible=icon]:hidden">
                <span className="block text-xs font-semibold">
                  {t.workspace}
                </span>
                <span className="block truncate text-[10px] text-muted-foreground">
                  Devices & operations
                </span>
              </span>
              <ChevronDown className="size-4 text-muted-foreground group-data-[collapsible=icon]:hidden" />
            </Button>
          </SidebarHeader>
          <SidebarSeparator />
          <SidebarContent className="px-2 py-2">
            {navGroups.map((group) => (
              <SidebarGroup key={group.label} className="py-1">
                <SidebarGroupLabel className="text-[10px] tracking-[0.14em]">
                  {locale === "ar"
                    ? (
                        {
                          WORKSPACE: "مساحة العمل",
                          OPERATIONS: "العمليات",
                          AUTOMATION: "الأتمتة",
                          ACCOUNT: "الحساب",
                          SECURITY: "الأمان والأسرار",
                        } as Record<string, string>
                      )[group.label]
                    : group.label}
                </SidebarGroupLabel>
                <SidebarGroupContent>
                  <SidebarMenu>
                    {group.items.filter((item) => primaryWorkspaceSections.includes(item.id as typeof primaryWorkspaceSections[number])).map((item) => {
                      const Icon = item.icon;
                      return (
                        <SidebarMenuItem key={item.id}>
                          <SidebarMenuButton
                            isActive={section === item.id}
                            tooltip={t[item.id] ?? item.id}
                            onClick={() => navigate(item.id)}
                          >
                            <Icon />
                            <span>{t[item.id] ?? item.id}</span>
                          </SidebarMenuButton>
                          {item.id === "hosts" && hosts.length > 0 && (
                            <SidebarMenuBadge>{hosts.length}</SidebarMenuBadge>
                          )}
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
              <div className="mb-1 flex items-center gap-2 text-xs font-semibold">
                <ShieldCheck className="size-4 text-primary" />
                {t.pro}
              </div>
              <p className="text-[11px] leading-relaxed text-muted-foreground">
                {t.encryptedNotice}
              </p>
            </div>
            <div className="px-2 text-xs text-muted-foreground">
              {locale === "ar"
                ? "إدارة الأجهزة والاتصال ووصول الوكلاء"
                : "Devices, connections and agent access"}
            </div>
            <Separator />
            <div className="flex items-center gap-2 px-1 py-1 group-data-[collapsible=icon]:justify-center">
              <div className="grid size-8 shrink-0 place-items-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
                {getProfileInitials(profile.name, profile.email)}
              </div>
              <div className="min-w-0 flex-1 group-data-[collapsible=icon]:hidden">
                <div className="truncate text-xs font-semibold">
                  {getProfileDisplayName(profile)}
                </div>
                <div className="truncate text-[10px] text-muted-foreground">
                  {profile.email}
                </div>
              </div>
              <Badge
                variant="secondary"
                className="group-data-[collapsible=icon]:hidden"
              >
                DEV
              </Badge>
            </div>
          </SidebarFooter>
        </Sidebar>

        <SidebarInset className="min-h-svh min-w-0 bg-muted/25">
          <header className="sticky top-0 z-30 flex min-h-16 items-center justify-between gap-2 border-b bg-background/95 px-3 py-2 shadow-[0_1px_0_rgb(15_30_20/2%)] backdrop-blur-xl supports-[backdrop-filter]:bg-background/85 sm:px-5 lg:px-7">
            <div className="flex min-w-0 flex-1 items-center gap-2.5 sm:gap-3">
              <SidebarTrigger className="size-10 shrink-0 rounded-xl" />
              <Separator orientation="vertical" className="hidden h-6 sm:block" />
              <div className="min-w-0 sm:hidden">
                <p className="truncate text-[10px] font-semibold uppercase tracking-[0.16em] text-muted-foreground">
                  Momken Terminal
                </p>
                <p className="truncate text-sm font-bold leading-5 text-foreground">
                  {currentTitle}
                </p>
              </div>
              <Breadcrumb className="hidden sm:flex">
                <BreadcrumbList className="text-xs">
                  <BreadcrumbItem>
                    <span className="text-muted-foreground">Momken Terminal</span>
                  </BreadcrumbItem>
                  <BreadcrumbSeparator />
                  <BreadcrumbItem>
                    <BreadcrumbPage className="font-semibold text-foreground">
                      {currentTitle}
                    </BreadcrumbPage>
                  </BreadcrumbItem>
                </BreadcrumbList>
              </Breadcrumb>
            </div>

            <div className="flex shrink-0 items-center gap-1 sm:gap-1.5">
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-10 rounded-xl"
                      aria-label={t.appearance}
                      onClick={() =>
                        setTheme(resolvedTheme === "dark" ? "light" : "dark")
                      }
                    />
                  }
                >
                  {shouldShowSunIcon(themeMounted, resolvedTheme) ? <Sun className="size-[18px]" /> : <Moon className="size-[18px]" />}
                </TooltipTrigger>
                <TooltipContent>{t.appearance}</TooltipContent>
              </Tooltip>

              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-10 rounded-xl sm:hidden"
                      aria-label={t.language}
                      onClick={() => setLocale(isRTL ? "en" : "ar")}
                    />
                  }
                >
                  <Globe2 className="size-[18px]" />
                </TooltipTrigger>
                <TooltipContent>{t.language}</TooltipContent>
              </Tooltip>
              <Button
                variant="outline"
                size="sm"
                onClick={() => setLocale(isRTL ? "en" : "ar")}
                className="hidden h-10 gap-1.5 rounded-xl px-3 sm:inline-flex"
              >
                <Globe2 className="size-3.5" />
                <span>{t.language}</span>
              </Button>

              <DropdownMenu>
                <DropdownMenuTrigger
                  render={
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-10 rounded-xl sm:w-auto sm:px-2"
                      aria-label={locale === "ar" ? "قائمة الحساب" : "Account menu"}
                    />
                  }
                >
                  <Avatar size="sm">
                    <AvatarFallback>MA</AvatarFallback>
                  </Avatar>
                  <span className="hidden sm:inline">
                    {locale === "ar" ? "المسؤول" : "Admin"}
                  </span>
                  <ChevronDown className="hidden size-3.5 text-muted-foreground sm:block" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="min-w-52">
                  <DropdownMenuLabel>
                    <span className="block text-xs font-semibold">
                      {getProfileDisplayName(profile)}
                    </span>
                    <span className="block text-xs font-normal text-muted-foreground">
                      {profile.email}
                    </span>
                  </DropdownMenuLabel>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    onClick={async () => {
                      await fetch("/api/v1/auth/logout", { method: "POST" });
                      window.location.replace("/login");
                    }}
                  >
                    {locale === "ar" ? "تسجيل الخروج" : "Sign out"}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </header>

          <main className="mx-auto flex w-full max-w-[1680px] flex-1 flex-col gap-5 px-3 py-5 pb-28 sm:gap-6 sm:px-5 sm:py-6 md:pb-8 lg:px-8 lg:py-8">
            <WorkspacePageHeader
              eyebrow="Momken Terminal"
              title={currentTitle}
              description={currentDescription[section]}
              statusLabel={apiOnline ? t.online : t.offline}
              status={apiOnline ? "online" : "offline"}
            />

            {section === "terminal" ? (
              <TerminalWorkspace
                hosts={agentHosts}
                locale={locale}
                initialHostID={preferredDeviceHost}
                onAddHost={() => { setSection("hosts"); setShowAddHost(true); }}
                onBack={() => navigate("hosts")}
              />
            ) : section === "files" ? (
              <FileBrowser
                hosts={agentHosts}
                locale={locale}
                initialHostID={preferredDeviceHost}
                onBack={() => navigate("hosts")}
              />
            ) : section === "hosts" ? (
              <div className="space-y-6">
                <DeviceOverview
                  devices={agentHosts}
                  filteredDevices={filteredHosts}
                  loading={loadingHosts}
                  online={apiOnline}
                  query={query}
                  locale={locale}
                  onQueryChange={setQuery}
                  onAddAgent={() => navigate("connect")}
                  onRenameDevice={async (id, name) => {
                    const response = await fetch(`/api/v1/hosts/${encodeURIComponent(id)}/name`, {
                      method: "PUT",
                      headers: { "Content-Type": "application/json" },
                      body: JSON.stringify({ name }),
                    });
                    const body = await response.json().catch(() => ({})) as { error?: string; name?: string };
                    if (!response.ok) throw new Error(body.error || "Could not rename device");
                    setHosts((current) => current.map((host) => host.id === id ? { ...host, name: body.name || name } : host));
                    toast.success(locale === "ar" ? "تم تغيير اسم الجهاز" : "Device name updated");
                  }}
                  onDeleteDevice={async (id) => {
                    const response = await fetch("/api/v1/hosts/" + encodeURIComponent(id), { method: "DELETE" });
                    const body = await response.json().catch(() => ({})) as { error?: string };
                    if (!response.ok) throw new Error(body.error || "Could not delete device");
                    setHosts((current) => current.filter((host) => host.id !== id));
                    toast.success(locale === "ar" ? "تم حذف الجهاز" : "Device deleted");
                  }}
                  onRefresh={() => {
                    setLoadingHosts(true);
                    fetch("/api/v1", { cache: "no-store" })
                      .then((response) => setApiOnline(isApiReachable(response.status)))
                      .catch(() => setApiOnline(false));
                    fetch("/api/v1/hosts", { cache: "no-store" })
                      .then((response) => {
                        if (!response.ok) throw new Error("API unavailable");
                        return response.json() as Promise<Host[]>;
                      })
                      .then((items) => {
                        setHosts(items);
                      })
                      .catch(() => {
                        toast.error(
                          locale === "ar"
                            ? "تعذر تحديث الأجهزة"
                            : "Could not refresh devices",
                        );
                      })
                      .finally(() => setLoadingHosts(false));
                  }}
                  onOpenOverview={(id) => {
                    setPreferredDeviceHost(id);
                    setSection("device");
                  }}
                />
              </div>
            ) : section === "device" || section === "docker" || section === "databases" || section === "processes" ? (
              <DeviceOperations hosts={agentHosts} locale={locale} view={section} initialHostID={preferredDeviceHost} onBack={() => navigate("hosts")} onNavigate={(next, hostID) => {
                setPreferredDeviceHost(hostID);
                setSection(next);
              }} />
            ) : section === "connect" ? (
              <AgentManager
              locale={locale}
              initialHostID={agentHostToLink}
              onAddSSHDevice={() => { setSection("hosts"); setShowAddHost(true); }}
            />
            ) : section === "agents" ? (
              <div className="space-y-6">
                <MCPTokenManager locale={locale} />
                <LocalMCPManager locale={locale} />
                <ExternalMCPIntegrations locale={locale} />
              </div>
            ) : section === "secrets" || section === "environment" ? (
              <SecretsManager locale={locale} view={section} />
            ) : section === "settings" ? (
              <div className="space-y-6">
                <EmailDeliverySettings locale={locale} />
                <OAuthConnectionsManager locale={locale} />
              </div>
            ) : null}
            <footer className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t pt-4 text-xs text-muted-foreground">
              <span>© 2026 Momken Terminal</span>
              <span className="flex items-center gap-2">
                <span className="size-2 rounded-full bg-emerald-500" />
                {t.local} · v0.2.0
              </span>
            </footer>
          </main>
        </SidebarInset>
        <nav
          aria-label={locale === "ar" ? "التنقل الرئيسي" : "Primary navigation"}
          className="fixed inset-x-0 bottom-0 z-40 grid grid-cols-5 gap-1 border-t bg-background/95 px-2 pt-2 pb-[calc(env(safe-area-inset-bottom)+0.5rem)] shadow-[0_-8px_28px_-18px_oklch(0.2_0.02_260/25%)] backdrop-blur-xl md:hidden"
        >
          {([
            { id: "connect" as const, icon: Cloud, label: t.agentConnect },
            { id: "hosts" as const, icon: Server, label: t.hosts },
            { id: "terminal" as const, icon: TerminalSquare, label: t.terminal },
            { id: "files" as const, icon: FolderOpen, label: t.files },
            { id: "settings" as const, icon: Settings, label: t.settings },
          ]).map((item) => {
            const Icon = item.icon;
            const active = section === item.id;
            return (
              <button
                key={item.id}
                type="button"
                aria-current={active ? "page" : undefined}
                onClick={() => navigate(item.id)}
                className={`flex min-h-14 flex-col items-center justify-center gap-1 rounded-xl text-[10px] font-semibold transition-colors ${active ? "bg-primary/10 text-primary" : "text-muted-foreground hover:bg-muted"}`}
              >
                <Icon className="size-5" strokeWidth={active ? 2.4 : 1.9} />
                <span>{item.label}</span>
              </button>
            );
          })}
        </nav>
      </SidebarProvider>

      <Dialog open={showSSHConfig} onOpenChange={setShowSSHConfig}>
        <DialogContent
          className="max-h-[min(90vh,800px)] overflow-y-auto sm:max-w-2xl"
          dir={isRTL ? "rtl" : "ltr"}
        >
          <DialogHeader>
            <DialogTitle>{t.importConfig}</DialogTitle>
            <DialogDescription>{t.configSecurity}</DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <Textarea
              value={sshConfigText}
              onChange={(event) => {
                setSSHConfigText(event.target.value);
                setParsedSSHConfig([]);
              }}
              rows={12}
              placeholder={t.configPlaceholder}
              className="font-mono text-xs"
            />
            <p className="text-xs text-muted-foreground">{t.identityNote}</p>
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={configBusy || !sshConfigText.trim()}
                onClick={() => void parseSSHConfig()}
              >
                {configBusy ? t.importing : t.parseConfig}
              </Button>
              {parsedSSHConfig.length > 0 && (
                <Button
                  type="button"
                  disabled={configBusy}
                  onClick={() => void importSSHConfig()}
                >
                  {configBusy
                    ? t.importing
                    : `${t.importHosts} (${parsedSSHConfig.length})`}
                </Button>
              )}
            </div>
            {parsedSSHConfig.length > 0 && (
              <div className="max-h-56 overflow-y-auto rounded-md border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Host</TableHead>
                      <TableHead>Endpoint</TableHead>
                      <TableHead>User</TableHead>
                      <TableHead>ProxyJump</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {parsedSSHConfig.map((entry) => (
                      <TableRow key={entry.alias}>
                        <TableCell className="font-medium">
                          {entry.alias}
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          {entry.hostname}:{entry.port}
                        </TableCell>
                        <TableCell>{entry.username}</TableCell>
                        <TableCell>
                          {entry.proxy_jump?.join(", ") ?? "—"}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setShowSSHConfig(false)}
            >
              {t.cancel}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={showAddHost} onOpenChange={setShowAddHost}>
        <DialogContent
          className="max-h-[min(90vh,760px)] overflow-y-auto sm:max-w-lg"
          dir={isRTL ? "rtl" : "ltr"}
        >
          <DialogHeader>
            <DialogTitle>{t.addHost}</DialogTitle>
            <DialogDescription>{t.encryptedNotice}</DialogDescription>
          </DialogHeader>
          <form onSubmit={saveHost} className="space-y-4">
            <FieldGroup>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field>
                  <FieldLabel htmlFor="host-name">{t.hostName}</FieldLabel>
                  <Input
                    id="host-name"
                    name="name"
                    required
                    maxLength={80}
                    placeholder="production-api-01"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="host-hostname">{t.hostname}</FieldLabel>
                  <Input
                    id="host-hostname"
                    name="hostname"
                    required
                    maxLength={255}
                    placeholder="server.example.com"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="host-port">{t.port}</FieldLabel>
                  <Input
                    id="host-port"
                    name="port"
                    type="number"
                    min="1"
                    max="65535"
                    defaultValue="22"
                    required
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="host-username">{t.username}</FieldLabel>
                  <Input
                    id="host-username"
                    name="username"
                    required
                    maxLength={80}
                    placeholder="ubuntu"
                  />
                </Field>
              </div>
              <Field>
                <FieldLabel>{t.jumpHost}</FieldLabel>
                <Select
                  value={selectedJumpHostID || "direct"}
                  onValueChange={(value) =>
                    setSelectedJumpHostID(
                      value === "direct" ? "" : (value ?? ""),
                    )
                  }
                >
                  <SelectTrigger>
                    <SelectValue placeholder={t.directConnection} />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="direct">{t.directConnection}</SelectItem>
                    {hosts.map((host) => (
                      <SelectItem key={host.id} value={host.id}>
                        {host.name} · {host.hostname}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <FieldDescription>{t.jumpHostHint}</FieldDescription>
              </Field>
              <Field>
                <FieldLabel>{t.authMethod}</FieldLabel>
                <Select
                  value={authType}
                  onValueChange={(value) =>
                    setAuthType(value as Host["auth_type"])
                  }
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="password">{t.password}</SelectItem>
                    <SelectItem value="private_key">{t.privateKey}</SelectItem>
                    <SelectItem value="vault_key">{t.vaultKey}</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              {authType === "vault_key" && (
                <Field>
                  <FieldLabel>{t.selectKey}</FieldLabel>
                  <Select
                    value={selectedKeyID}
                    onValueChange={(value) => setSelectedKeyID(value ?? "")}
                  >
                    <SelectTrigger>
                      <SelectValue placeholder={t.selectKey} />
                    </SelectTrigger>
                    <SelectContent>
                      {sshKeys.map((key) => (
                        <SelectItem key={key.id} value={key.id}>
                          {key.name} · {key.key_type}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {sshKeys.length === 0 && (
                    <FieldDescription>{t.noKeys}</FieldDescription>
                  )}
                </Field>
              )}
              {authType !== "agent" && authType !== "vault_key" && (
                <Field>
                  <FieldLabel htmlFor="host-credential">
                    {t.credential}
                  </FieldLabel>
                  {authType === "private_key" ? (
                    <Textarea
                      id="host-credential"
                      name="credential"
                      required
                      rows={5}
                      placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                      className="font-mono text-xs"
                    />
                  ) : (
                    <Input
                      id="host-credential"
                      name="credential"
                      type="password"
                      required
                      autoComplete="new-password"
                    />
                  )}
                  <FieldDescription>{t.encryptedNotice}</FieldDescription>
                </Field>
              )}
              <Field>
                <FieldLabel htmlFor="host-notes">
                  {t.notes} ({t.optional})
                </FieldLabel>
                <Textarea id="host-notes" name="notes" rows={2} />
              </Field>
              {hostError && <FieldError>{hostError}</FieldError>}
            </FieldGroup>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setShowAddHost(false)}
              >
                {t.cancel}
              </Button>
              <Button
                type="submit"
                disabled={
                  savingHost || (authType === "vault_key" && !selectedKeyID)
                }
              >
                {savingHost ? t.saving : t.save}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
