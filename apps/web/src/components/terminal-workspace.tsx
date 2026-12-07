"use client";

import { usesAgentTransport } from "@/lib/device-connections";
import { useEffect, useRef, useState } from "react";
import type { Terminal } from "@xterm/xterm";
import type { FitAddon } from "@xterm/addon-fit";
import {
  AlertCircle,
  ArrowLeft,
  Maximize2,
  Minimize2,
  CheckCircle2,
  CircleStop,
  Plug,
  Plus,
  RefreshCw,
  TerminalSquare,
  Wifi,
  X,
} from "lucide-react";
import { toast } from "sonner";
import {
  addTerminalTab,
  closeTerminalTab,
  type TerminalTab,
} from "@/lib/terminal-tabs";
import {
  parseTerminalWorkspace,
  serializeTerminalWorkspace,
  TERMINAL_WORKSPACE_STORAGE_KEY,
} from "@/lib/terminal-workspace";
import { TerminalSessionHistory } from "@/components/terminal-session-history";
import { TunnelManager } from "@/components/tunnel-manager";

import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

type HostOption = {
  id: string;
  name: string;
  hostname: string;
  port: number;
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
};
type Locale = "ar" | "en";
type Status = "idle" | "connecting" | "connected" | "closed" | "error";
type TerminalInstance = { terminal: Terminal; fit: FitAddon };

const messages = {
  en: {
    title: "Terminal workspace",
    description:
      "Open an interactive shell over direct SSH or an outbound Agent connection.",
    chooseHost: "SSH host",
    placeholder: "Select a saved host",
    connect: "Connect",
    disconnect: "Disconnect",
    reconnect: "Reconnect",
    addHost: "Add host",
    noHosts: "No saved hosts yet. Add a host before opening a terminal.",
    idle: "Ready",
    connecting: "Connecting",
    connected: "Connected",
    closed: "Session closed",
    error: "Connection error",
    empty: "Select a host, then connect to open a secure terminal session.",
    connectingText: "Establishing an SSH connection…",
    hostKeyHelp:
      "Direct SSH requires a trusted host key; Agent sessions use the enrolled outbound HTTPS connection.",
    sessionClosed: "Remote shell session ended.",
    inputFailed: "Terminal input could not be sent.",
    outputFailed: "Terminal output stream ended unexpectedly.",
  },
  ar: {
    title: "مساحة الطرفية",
    description: "افتح جلسة طرفية تفاعلية عبر SSH المباشر أو اتصال Agent صادر.",
    chooseHost: "خادم SSH",
    placeholder: "اختر خادماً محفوظاً",
    connect: "اتصال",
    disconnect: "قطع الاتصال",
    reconnect: "إعادة الاتصال",
    addHost: "إضافة خادم",
    noHosts: "لا توجد خوادم محفوظة. أضف خادماً قبل فتح الطرفية.",
    idle: "جاهز",
    connecting: "جارٍ الاتصال",
    connected: "متصل",
    closed: "انتهت الجلسة",
    error: "خطأ في الاتصال",
    empty: "اختر خادماً ثم اتصل لفتح جلسة طرفية آمنة.",
    connectingText: "جارٍ إنشاء اتصال SSH…",
    hostKeyHelp:
      "يتطلب SSH المباشر مفتاحاً موثوقاً؛ يستخدم Agent اتصال HTTPS الصادر المعتمد مسبقاً.",
    sessionClosed: "انتهت جلسة shell البعيدة.",
    inputFailed: "تعذر إرسال إدخال الطرفية.",
    outputFailed: "انقطع تدفق مخرجات الطرفية بشكل غير متوقع.",
  },
};

function TerminalSessionPane({
  hosts,
  locale,
  onAddHost,
  initialHost,
  onHostChange,
  fullscreen,
}: {
  hosts: HostOption[];
  locale: Locale;
  onAddHost: () => void;
  initialHost: string;
  onHostChange: (hostId: string) => void;
  fullscreen: boolean;
}) {
  const [selectedHost, setSelectedHost] = useState(initialHost);
  const [status, setStatus] = useState<Status>("idle");
  const [error, setError] = useState("");
  const [sessionId, setSessionId] = useState("");
  const containerRef = useRef<HTMLDivElement>(null);
  const instanceRef = useRef<TerminalInstance | null>(null);
  const sessionRef = useRef("");
  const readerRef = useRef<ReadableStreamDefaultReader<Uint8Array> | null>(
    null,
  );
  const inputQueueRef = useRef("");
  const inputTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const t = messages[locale];

  function disposeTerminal() {
    if (inputTimerRef.current) clearTimeout(inputTimerRef.current);
    inputTimerRef.current = null;
    readerRef.current?.cancel().catch(() => undefined);
    readerRef.current = null;
    instanceRef.current?.terminal.dispose();
    instanceRef.current = null;
  }

  async function disconnect() {
    const id = sessionRef.current;
    sessionRef.current = "";
    setSessionId("");
    disposeTerminal();
    if (id) {
      try {
        await fetch("/api/v1/terminal/sessions/" + id, { method: "DELETE" });
      } catch {}
    }
    setStatus("idle");
    setError("");
  }

  async function connect() {
    if (!selectedHost || !containerRef.current) return;
    disposeTerminal();
    setStatus("connecting");
    setError("");
    setSessionId(sessionRef.current);

    let terminal: TerminalInstance["terminal"] | null = null;
    try {
      const [xtermModule, fitModule] = await Promise.all([
        import("@xterm/xterm"),
        import("@xterm/addon-fit"),
      ]);
      const createdTerminal = new xtermModule.Terminal({
        cursorBlink: true,
        convertEol: true,
        scrollback: 5000,
        fontSize: 13,
        fontFamily: "'IBM Plex Mono', 'SFMono-Regular', Consolas, monospace",
        theme: {
          background: "#0b1220",
          foreground: "#e5e7eb",
          cursor: "#a5b4fc",
          selectionBackground: "#334155",
          black: "#111827",
          red: "#f87171",
          green: "#4ade80",
          yellow: "#facc15",
          blue: "#60a5fa",
          magenta: "#c084fc",
          cyan: "#22d3ee",
          white: "#e5e7eb",
          brightBlack: "#64748b",
          brightRed: "#fca5a5",
          brightGreen: "#86efac",
          brightYellow: "#fde68a",
          brightBlue: "#93c5fd",
          brightMagenta: "#d8b4fe",
          brightCyan: "#67e8f9",
          brightWhite: "#f8fafc",
        },
      });
      const fit = new fitModule.FitAddon();
      createdTerminal.loadAddon(fit);
      createdTerminal.open(containerRef.current);
      fit.fit();
      terminal = createdTerminal;
      instanceRef.current = { terminal: createdTerminal, fit };

      createdTerminal.writeln("Momken Terminal · SSH");
      createdTerminal.writeln("Preparing secure connection…");

      let id = sessionRef.current;
      let streamURL = "";
      if (!id) {
        const createResponse = await fetch("/api/v1/terminal/sessions", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            host_id: selectedHost,
            cols: createdTerminal.cols,
            rows: createdTerminal.rows,
          }),
        });
        const created = await createResponse.json();
        if (!createResponse.ok)
          throw new Error(created.error ?? "Could not create SSH session");
        id = String(created.id);
        streamURL = String(created.stream_url);
        sessionRef.current = id;
        setSessionId(id);
      } else {
        streamURL = "/api/v1/terminal/sessions/" + id + "/stream";
      }

      const streamResponse = await fetch(streamURL, { cache: "no-store" });
      if (!streamResponse.ok || !streamResponse.body) {
        const payload = await streamResponse.json().catch(() => ({}));
        throw new Error(
          payload.error ?? "Could not open terminal output stream",
        );
      }
      const reader = streamResponse.body.getReader();
      readerRef.current = reader;

      createdTerminal.clear();
      createdTerminal.focus();
      setStatus("connected");
      toast.success(
        locale === "ar" ? "تم الاتصال بالخادم" : "SSH session connected",
      );

      const flushInput = () => {
        const data = inputQueueRef.current;
        inputQueueRef.current = "";
        const currentId = sessionRef.current;
        if (!data || !currentId) return;
        void fetch("/api/v1/terminal/sessions/" + currentId + "/input", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ data }),
        })
          .then((response) => {
            if (!response.ok)
              terminal?.write("\r\n\x1b[31m" + t.inputFailed + "\x1b[0m\r\n");
          })
          .catch(() =>
            terminal?.write("\r\n\x1b[31m" + t.inputFailed + "\x1b[0m\r\n"),
          );
      };

      createdTerminal.onData((data) => {
        inputQueueRef.current += data;
        if (inputTimerRef.current) clearTimeout(inputTimerRef.current);
        inputTimerRef.current = setTimeout(flushInput, 20);
      });
      createdTerminal.onResize(({ cols, rows }) => {
        const currentId = sessionRef.current;
        if (!currentId) return;
        void fetch("/api/v1/terminal/sessions/" + currentId + "/resize", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cols, rows }),
        }).catch(() => undefined);
      });

      const observer = new ResizeObserver(() => fit.fit());
      if (containerRef.current) observer.observe(containerRef.current);
      const originalDispose = createdTerminal.dispose.bind(createdTerminal);
      createdTerminal.dispose = () => {
        observer.disconnect();
        originalDispose();
      };

      let buffer = "";
      const decoder = new TextDecoder();
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        let boundary = buffer.indexOf("\n\n");
        while (boundary !== -1) {
          const event = buffer.slice(0, boundary);
          buffer = buffer.slice(boundary + 2);
          const dataLine = event
            .split("\n")
            .find((line) => line.startsWith("data:"));
          if (dataLine) {
            try {
              const message = JSON.parse(dataLine.slice(5).trim()) as {
                type: string;
                data?: string;
              };
              if (message.type === "output" && message.data)
                createdTerminal.write(message.data);
              if (message.type === "exit") {
                createdTerminal.writeln(
                  "\r\n\x1b[90m" + t.sessionClosed + "\x1b[0m",
                );
                setStatus("closed");
                sessionRef.current = "";
                setSessionId("");
                return;
              }
            } catch {
              // Ignore malformed SSE frames; the next valid frame remains usable.
            }
          }
          boundary = buffer.indexOf("\n\n");
        }
      }
      if (sessionRef.current) {
        createdTerminal.writeln("\r\n\x1b[31m" + t.outputFailed + "\x1b[0m");
        setStatus("closed");
      }
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : t.error;
      setError(message);
      setStatus("error");
      terminal?.writeln("\r\n\x1b[31m" + message + "\x1b[0m");
      toast.error(t.error, { description: message });
      if (sessionRef.current) setSessionId(sessionRef.current);
    }
  }

  useEffect(() => {
    return () => {
      const id = sessionRef.current;
      sessionRef.current = "";
      if (inputTimerRef.current) clearTimeout(inputTimerRef.current);
      readerRef.current?.cancel().catch(() => undefined);
      instanceRef.current?.terminal.dispose();
      if (id)
        void fetch("/api/v1/terminal/sessions/" + id, {
          method: "DELETE",
        }).catch(() => undefined);
    };
  }, []);

  const active = status === "connected";
  const statusLabel =
    status === "connected"
      ? t.connected
      : status === "connecting"
        ? t.connecting
        : status === "closed"
          ? t.closed
          : status === "error"
            ? t.error
            : t.idle;

  return (
    <Card className={fullscreen ? "flex min-h-0 flex-1 flex-col overflow-hidden" : "overflow-hidden"}>
      <CardHeader className="gap-3 border-b bg-card sm:flex-row sm:items-center sm:justify-between">
        <div className="space-y-1">
          <CardTitle className="flex items-center gap-2">
            <TerminalSquare className="size-4 text-primary" />
            {t.title}
          </CardTitle>
          <CardDescription>{t.description}</CardDescription>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge
            variant={
              active
                ? "secondary"
                : status === "error"
                  ? "destructive"
                  : "outline"
            }
          >
            {active ? (
              <CheckCircle2 className="me-1 size-3" />
            ) : status === "connecting" ? (
              <RefreshCw className="me-1 size-3 animate-spin" />
            ) : (
              <Wifi className="me-1 size-3" />
            )}
            {statusLabel}
          </Badge>
          {active ? (
            <Button
              variant="destructive"
              size="sm"
              onClick={() => void disconnect()}
            >
              <CircleStop data-icon="inline-start" />
              {t.disconnect}
            </Button>
          ) : (
            <Button
              size="sm"
              disabled={!selectedHost || status === "connecting"}
              onClick={() => void connect()}
            >
              <Plug data-icon="inline-start" />
              {status === "error" || status === "closed"
                ? t.reconnect
                : t.connect}
            </Button>
          )}
        </div>
      </CardHeader>
      <CardContent className={fullscreen ? "min-h-0 flex-1 space-y-3 overflow-auto p-3" : "space-y-4 p-4"}>
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <Field className="max-w-xl flex-1">
            <FieldLabel>{t.chooseHost}</FieldLabel>
            <Select
              value={selectedHost}
              onValueChange={(value) => {
                const next = value ?? "";
                setSelectedHost(next);
                onHostChange(next);
              }}
              disabled={active || status === "connecting"}
            >
              <SelectTrigger>
                <SelectValue placeholder={t.placeholder} />
              </SelectTrigger>
              <SelectContent>
                {hosts.map((host) => (
                  <SelectItem key={host.id} value={host.id}>
                    {host.name} ·{" "}
                    {usesAgentTransport(host)
                      ? "Agent"
                      : host.hostname + ":" + host.port}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          {!hosts.length && (
            <Button variant="outline" onClick={onAddHost}>
              <Plus data-icon="inline-start" />
              {t.addHost}
            </Button>
          )}
        </div>
        <div className="overflow-hidden rounded-xl border border-slate-800 bg-[#0b1220]">
          <div className="flex h-10 items-center gap-2 border-b border-white/10 bg-[#111b2d] px-4">
            <span className="size-2.5 rounded-full bg-red-400" />
            <span className="size-2.5 rounded-full bg-amber-400" />
            <span className="size-2.5 rounded-full bg-emerald-400" />
            <span className="ms-2 text-[11px] text-slate-400">
              {hosts.find((host) => host.id === selectedHost)?.name ??
                "momken-terminal"}{" "}
              — xterm
            </span>
            {active && (
              <Badge
                variant="outline"
                className="ms-auto border-emerald-900 text-emerald-300"
              >
                <Wifi className="me-1 size-3" />
                {hosts.find((host) => host.id === selectedHost) && usesAgentTransport(hosts.find((host) => host.id === selectedHost)!)
                  ? "Agent · HTTPS"
                  : "SSH"}
              </Badge>
            )}
          </div>
          <div className={fullscreen ? "relative min-h-0 p-2" : "relative min-h-[360px] p-3 sm:min-h-[480px]"}>
            <div ref={containerRef} className={fullscreen ? "h-[calc(100dvh-300px)] min-h-[220px] w-full sm:h-[calc(100dvh-270px)]" : "h-[340px] w-full sm:h-[455px]"} />
            {status === "idle" && (
              <div className="pointer-events-none absolute inset-0 flex items-center justify-center px-6 text-center text-xs text-slate-500">
                {hosts.length ? t.empty : t.noHosts}
              </div>
            )}
            {status === "connecting" && (
              <div className="pointer-events-none absolute bottom-4 start-4 flex items-center gap-2 text-xs text-slate-400">
                <RefreshCw className="size-3 animate-spin" />
                {t.connectingText}
              </div>
            )}
          </div>
        </div>
        <div className="flex flex-col gap-2 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
          <span className="flex items-center gap-1.5">
            <AlertCircle className="size-3.5" />
            {t.hostKeyHelp}
          </span>
          {sessionId && (
            <span className="font-mono text-[10px]">
              Session {sessionId.slice(0, 8)}
            </span>
          )}
        </div>
        {error && (
          <Alert variant="destructive">
            <AlertCircle />
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        {active &&
          sessionId &&
          hosts.find((host) => host.id === selectedHost)?.connection_type !==
            "agent" && <TunnelManager sessionId={sessionId} locale={locale} />}
      </CardContent>
    </Card>
  );
}

export function TerminalWorkspace({
  hosts,
  locale,
  onAddHost,
  initialHostID = "",
  onBack,
}: {
  hosts: HostOption[];
  locale: Locale;
  onAddHost: () => void;
  initialHostID?: string;
  onBack?: () => void;
}) {
  const [tabs, setTabs] = useState<TerminalTab[]>([]);
  const [activeId, setActiveId] = useState("");
  const [restored, setRestored] = useState(false);
  const [fullscreen, setFullscreen] = useState(true);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const saved = parseTerminalWorkspace(
        window.localStorage.getItem(TERMINAL_WORKSPACE_STORAGE_KEY),
      );
      if (saved) {
        const validTabs = saved.tabs.map((tab) => {
          const host = hosts.find((item) => item.id === tab.hostId);
          return host ? { ...tab, label: host.name } : { ...tab, hostId: "" };
        });
        if (initialHostID) {
          const host = hosts.find((item) => item.id === initialHostID);
          const preferred = validTabs.find(
            (tab) => tab.hostId === initialHostID,
          );
          if (preferred) {
            setTabs(validTabs);
            setActiveId(preferred.id);
          } else {
            const first = {
              id: "terminal-" + crypto.randomUUID(),
              hostId: initialHostID,
              label: host?.name ?? "Terminal",
            };
            setTabs([...validTabs, first]);
            setActiveId(first.id);
          }
        } else {
          setTabs(validTabs);
          setActiveId(
            validTabs.some((tab) => tab.id === saved.activeId)
              ? saved.activeId
              : (validTabs[0]?.id ?? ""),
          );
        }
      } else {
        const host =
          hosts.find((item) => item.id === initialHostID) ?? hosts[0];
        const first = {
          id: "terminal-" + crypto.randomUUID(),
          hostId: host?.id ?? "",
          label:
            host?.name ?? (locale === "ar" ? "طرفية جديدة" : "New terminal"),
        };
        setTabs([first]);
        setActiveId(first.id);
      }
      setRestored(true);
    }, 0);
    return () => window.clearTimeout(timer);
    // Restore once per mount; host inventory is already loaded by the parent workspace.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (!restored) return;
    try {
      window.localStorage.setItem(
        TERMINAL_WORKSPACE_STORAGE_KEY,
        serializeTerminalWorkspace({ tabs, activeId }),
      );
    } catch {
      toast.error(
        locale === "ar"
          ? "تعذر حفظ ترتيب الطرفيات محلياً"
          : "Could not save terminal layout locally",
      );
    }
  }, [tabs, activeId, restored, locale]);

  function addTab(preferredHostId?: string, preferredHostName?: string) {
    if (tabs.length >= 8) {
      toast.error(
        locale === "ar"
          ? "الحد الأقصى 8 جلسات طرفية"
          : "You can open up to 8 terminal tabs",
      );
      return;
    }
    const host = hosts.find((item) => item.id === preferredHostId) ?? hosts[0];
    const tab: TerminalTab = {
      id: crypto.randomUUID(),
      hostId: host?.id ?? preferredHostId ?? "",
      label:
        host?.name ??
        preferredHostName ??
        (locale === "ar" ? "طرفية جديدة" : "New terminal"),
    };
    setTabs((current) => addTerminalTab(current, tab));
    setActiveId(tab.id);
  }

  function closeTab(id: string) {
    const result = closeTerminalTab(tabs, id, activeId);
    setTabs(result.tabs);
    setActiveId(result.activeId);
  }

  if (!restored)
    return (
      <Card className="space-y-3 p-4">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-64 w-full" />
      </Card>
    );

  return (
    <div className={fullscreen ? "fixed inset-0 z-50 flex flex-col gap-2 overflow-hidden bg-background p-2 sm:p-4" : "space-y-3"}>
      <div className="flex shrink-0 items-center justify-between gap-2 rounded-xl border bg-card px-3 py-2">
        <div className="flex min-w-0 items-center gap-2">
          {onBack && <Button type="button" size="icon" variant="ghost" onClick={onBack} aria-label={locale === "ar" ? "رجوع للأجهزة" : "Back to devices"}><ArrowLeft className="size-4" /></Button>}
          <div className="min-w-0"><p className="truncate text-sm font-semibold">{locale === "ar" ? "الطرفية" : "Terminal"}</p><p className="truncate text-[11px] text-muted-foreground">{locale === "ar" ? "جلسة تفاعلية آمنة" : "Secure interactive session"}</p></div>
        </div>
        <Button type="button" size="sm" variant="outline" onClick={() => setFullscreen((value) => !value)}><>{fullscreen ? <Minimize2 className="size-4" /> : <Maximize2 className="size-4" />}{locale === "ar" ? (fullscreen ? "تصغير" : "ملء الشاشة") : (fullscreen ? "Exit full screen" : "Full screen")}</></Button>
      </div>
      {!fullscreen && <TerminalSessionHistory
        locale={locale}
        onReopen={(hostId, hostName) => addTab(hostId, hostName)}
      />}
      <div className="flex shrink-0 items-center gap-2 overflow-x-auto rounded-xl border bg-card p-2">
        <div className="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
          {tabs.map((tab, index) => (
            <div
              key={tab.id}
              className={`flex shrink-0 items-center gap-1 rounded-lg border px-2 py-1.5 text-xs ${activeId === tab.id ? "border-primary/40 bg-primary/10 text-foreground" : "border-transparent text-muted-foreground hover:bg-muted"}`}
            >
              <Button
                type="button"
                size="sm"
                variant={activeId === tab.id ? "secondary" : "ghost"}
                onClick={() => setActiveId(tab.id)}
                className="h-7 max-w-36 justify-start gap-2 px-2"
                aria-current={activeId === tab.id ? "page" : undefined}
              >
                <TerminalSquare className="size-3.5 shrink-0" />
                <span className="truncate">
                  {tab.label ||
                    (locale === "ar"
                      ? "طرفية " + (index + 1)
                      : "Terminal " + (index + 1))}
                </span>
              </Button>
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                onClick={() => closeTab(tab.id)}
                aria-label={
                  locale === "ar" ? "إغلاق الطرفية" : "Close terminal"
                }
              >
                <X className="size-3.5" />
              </Button>
            </div>
          ))}
        </div>
        <Button
          size="icon"
          variant="outline"
          onClick={() => addTab()}
          disabled={tabs.length >= 8}
          aria-label={locale === "ar" ? "فتح طرفية جديدة" : "New terminal tab"}
        >
          <Plus className="size-4" />
        </Button>
      </div>
      {tabs.length === 0 ? (
        <Empty className="min-h-48 border border-dashed">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <TerminalSquare />
            </EmptyMedia>
            <EmptyTitle>
              {locale === "ar"
                ? "لا توجد جلسات طرفية مفتوحة"
                : "No terminal tabs are open"}
            </EmptyTitle>
            <EmptyDescription>
              {locale === "ar"
                ? "افتح طرفية جديدة لبدء جلسة آمنة."
                : "Open a new terminal to start a secure session."}
            </EmptyDescription>
          </EmptyHeader>
          <Button onClick={() => addTab()}>
            <Plus data-icon="inline-start" />
            {locale === "ar" ? "فتح طرفية" : "Open terminal"}
          </Button>
        </Empty>
      ) : (
        tabs.map((tab) => (
          <div
            key={tab.id}
            className={activeId === tab.id ? "block" : "hidden"}
          >
            <TerminalSessionPane
              hosts={hosts}
              locale={locale}
              onAddHost={onAddHost}
              initialHost={tab.hostId}
              fullscreen={fullscreen}
              onHostChange={(hostId) =>
                setTabs((current) =>
                  current.map((item) =>
                    item.id === tab.id
                      ? {
                          ...item,
                          hostId,
                          label:
                            hosts.find((host) => host.id === hostId)?.name ??
                            item.label,
                        }
                      : item,
                  ),
                )
              }
            />
          </div>
        ))
      )}
    </div>
  );
}
