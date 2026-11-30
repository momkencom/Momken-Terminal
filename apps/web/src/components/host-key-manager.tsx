"use client";

import { useState } from "react";
import {
  Fingerprint,
  ShieldAlert,
  ShieldCheck,
  RefreshCw,
  Trash2,
  Activity,
  History,
  CheckCircle2,
  XCircle,
  CircleHelp,
} from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ConfirmActionDialog } from "@/components/confirm-action-dialog";

type Host = {
  id: string;
  name: string;
  hostname: string;
  port: number;
  trusted_host_key_fingerprint?: string;
};
type Locale = "ar" | "en";
type Probe = {
  algorithm: string;
  fingerprint: string;
  public_key: string;
  status: "untrusted";
};
type DiagnosticPhase = {
  name: string;
  host?: string;
  fingerprint?: string;
  algorithm?: string;
  status: string;
  duration_ms: number;
  message?: string;
};
type Diagnostic = {
  hostname: string;
  port: number;
  checked_at: string;
  address?: string;
  fingerprint?: string;
  algorithm?: string;
  host_key_status: string;
  host_key_host?: string;
  phases: DiagnosticPhase[];
};
type SecurityEvent = {
  id: number;
  action: string;
  previous_fingerprint?: string;
  current_fingerprint?: string;
  created_at: string;
};

export function HostKeyManager({
  hosts,
  locale,
}: {
  hosts: Host[];
  locale: Locale;
}) {
  const [probes, setProbes] = useState<Record<string, Probe>>({});
  const [trusted, setTrusted] = useState<Record<string, string>>({});
  const [untrusted, setUntrusted] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState<string | null>(null);
  const [diagnostics, setDiagnostics] = useState<Record<string, Diagnostic>>(
    {},
  );
  const [history, setHistory] = useState<Record<string, SecurityEvent[]>>({});
  const [expandedHistory, setExpandedHistory] = useState<
    Record<string, boolean>
  >({});
  const [confirmAction, setConfirmAction] = useState<{
    kind: "trust" | "untrust";
    host: Host;
  } | null>(null);
  const ar = locale === "ar";
  async function loadHistory(host: Host) {
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/security-events`);
      if (!response.ok) throw new Error("History unavailable");
      const events = await response.json();
      setHistory((old) => ({ ...old, [host.id]: events }));
    } catch {
      /* History is supplementary; do not hide host management controls. */
    }
  }
  async function diagnose(host: Host) {
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/diagnostics`, {
        cache: "no-store",
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Diagnostics failed");
      setDiagnostics((old) => ({ ...old, [host.id]: data }));
      toast.success(
        ar ? "اكتمل فحص الاتصال" : "Connection diagnostics completed",
      );
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Diagnostics failed",
      );
    } finally {
      setBusy(null);
    }
  }
  async function probe(host: Host) {
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/host-key/probe`, {
        method: "POST",
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Probe failed");
      setProbes((old) => ({ ...old, [host.id]: data }));
      toast.success(
        ar
          ? "تم جلب البصمة؛ قارنها بمصدر موثوق قبل الاعتماد"
          : "Fingerprint retrieved. Verify it out of band before trusting.",
      );
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Probe failed");
    } finally {
      setBusy(null);
    }
  }
  function trust(host: Host) {
    if (!probes[host.id]) return;
    setConfirmAction({ kind: "trust", host });
  }
  async function confirmTrust(host: Host) {
    const probeData = probes[host.id];
    if (!probeData) return;
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/host-key/trust`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          public_key: probeData.public_key,
          fingerprint: probeData.fingerprint,
        }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Trust failed");
      setTrusted((old) => ({ ...old, [host.id]: probeData.fingerprint }));
      setUntrusted((old) => ({ ...old, [host.id]: false }));
      await loadHistory(host);
      toast.success(ar ? "تم اعتماد مفتاح الخادم" : "Host key trusted");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Trust failed");
    } finally {
      setBusy(null);
    }
  }
  function untrust(host: Host) {
    setConfirmAction({ kind: "untrust", host });
  }
  async function confirmUntrust(host: Host) {
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/host-key`, {
        method: "DELETE",
      });
      if (!response.ok) throw new Error("Could not remove trust");
      setTrusted((old) => {
        const next = { ...old };
        delete next[host.id];
        return next;
      });
      setUntrusted((old) => ({ ...old, [host.id]: true }));
      setProbes((old) => {
        const next = { ...old };
        delete next[host.id];
        return next;
      });
      await loadHistory(host);
      toast.success(ar ? "تمت إزالة الثقة" : "Trust removed");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Request failed");
    } finally {
      setBusy(null);
    }
  }
  async function confirmPendingAction() {
    if (!confirmAction) return;
    const action = confirmAction;
    setConfirmAction(null);
    if (action.kind === "trust") await confirmTrust(action.host);
    else await confirmUntrust(action.host);
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Fingerprint className="size-5" />
          {ar ? "هوية خوادم SSH" : "SSH host identity"}
        </CardTitle>
        <CardDescription>
          {ar
            ? "اجلب بصمة المفتاح ثم تحقق منها عبر قناة مستقلة قبل اعتمادها. أي تغيير لاحق سيُرفض."
            : "Retrieve a fingerprint, verify it through an independent channel, then trust it. Any later key change is rejected."}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {!hosts.length && (
          <p className="text-sm text-muted-foreground">
            {ar ? "أضف خادماً أولاً." : "Add a host first."}
          </p>
        )}
        {hosts.map((host) => (
          <div
            key={host.id}
            className="flex flex-col gap-3 rounded-lg border p-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between"
          >
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm font-medium">{host.name}</span>
                {!untrusted[host.id] &&
                (trusted[host.id] || host.trusted_host_key_fingerprint) ? (
                  <Badge>
                    <ShieldCheck className="size-3" />
                    {ar ? "مفتاح موثوق" : "Trusted"}
                  </Badge>
                ) : (
                  <Badge variant="outline">
                    <ShieldAlert className="size-3" />
                    {ar ? "غير متحقق" : "Not verified"}
                  </Badge>
                )}
              </div>
              <p className="font-mono text-xs text-muted-foreground">
                {host.hostname}:{host.port}
              </p>
              {!untrusted[host.id] &&
                (trusted[host.id] || host.trusted_host_key_fingerprint) && (
                  <p className="break-all font-mono text-xs">
                    {trusted[host.id] || host.trusted_host_key_fingerprint}
                  </p>
                )}
              {probes[host.id] && (
                <p className="break-all font-mono text-xs text-muted-foreground">
                  {probes[host.id].algorithm} · {probes[host.id].fingerprint}
                </p>
              )}
            </div>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={busy === host.id}
                onClick={() => probe(host)}
              >
                <RefreshCw className="size-3.5" />
                {ar ? "جلب البصمة" : "Probe key"}
              </Button>
              {probes[host.id] &&
                probes[host.id].fingerprint !==
                  (untrusted[host.id]
                    ? ""
                    : trusted[host.id] ||
                      host.trusted_host_key_fingerprint) && (
                  <Button
                    size="sm"
                    disabled={busy === host.id}
                    onClick={() => trust(host)}
                  >
                    <ShieldCheck className="size-3.5" />
                    {ar
                      ? "اعتماد/استبدال بعد التحقق"
                      : "Trust / replace after verification"}
                  </Button>
                )}
              {!untrusted[host.id] &&
                (trusted[host.id] || host.trusted_host_key_fingerprint) && (
                  <Button
                    size="sm"
                    variant="destructive"
                    disabled={busy === host.id}
                    onClick={() => untrust(host)}
                  >
                    <Trash2 className="size-3.5" />
                    {ar ? "إزالة الثقة" : "Remove trust"}
                  </Button>
                )}
              <Button
                size="sm"
                variant="secondary"
                disabled={busy === host.id}
                onClick={() => diagnose(host)}
              >
                <Activity className="size-3.5" />
                {ar ? "تشخيص الاتصال" : "Diagnose"}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setExpandedHistory((old) => ({
                    ...old,
                    [host.id]: !old[host.id],
                  }));
                  if (!history[host.id]) void loadHistory(host);
                }}
              >
                <History className="size-3.5" />
                {ar ? "السجل" : "History"}
              </Button>
            </div>
            {diagnostics[host.id] && (
              <div className="w-full rounded-md bg-muted/50 p-3 sm:basis-full">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <span className="text-sm font-medium">
                    {ar ? "نتائج التشخيص" : "Diagnostic results"}
                  </span>
                  <Badge
                    variant={
                      diagnostics[host.id].phases.every(
                        (phase) =>
                          phase.status === "passed" ||
                          phase.status === "delegated",
                      )
                        ? "default"
                        : "destructive"
                    }
                  >
                    {diagnostics[host.id].host_key_status === "trusted"
                      ? ar
                        ? "المفتاح موثوق"
                        : "Key trusted"
                      : diagnostics[host.id].host_key_status === "changed"
                        ? ar
                          ? "تغير المفتاح"
                          : "Key changed"
                        : diagnostics[host.id].host_key_status === "untrusted"
                          ? ar
                            ? "مفتاح غير موثوق"
                            : "Untrusted key"
                          : ar
                            ? "غير متاح"
                            : "Unavailable"}
                    {diagnostics[host.id].host_key_host
                      ? ` · ${diagnostics[host.id].host_key_host}`
                      : ""}
                  </Badge>
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  {diagnostics[host.id].phases.map((phase) => (
                    <div
                      key={phase.name}
                      className="flex items-start gap-2 text-xs"
                    >
                      <span className="mt-0.5">
                        {phase.status === "passed" ? (
                          <CheckCircle2 className="size-4 text-emerald-600" />
                        ) : phase.status === "failed" ||
                          phase.status === "blocked" ? (
                          <XCircle className="size-4 text-destructive" />
                        ) : (
                          <CircleHelp className="size-4 text-muted-foreground" />
                        )}
                      </span>
                      <span className="min-w-0">
                        <b>{phase.name}</b>
                        {phase.host && (
                          <span className="text-muted-foreground">
                            {" "}
                            · {phase.host}
                          </span>
                        )}
                        {phase.status === "delegated" && (
                          <span className="text-muted-foreground">
                            {" "}
                            · {ar ? "عبر القفزة السابقة" : "via previous hop"}
                          </span>
                        )}{" "}
                        · {phase.message}{" "}
                        <span className="text-muted-foreground">
                          ({phase.duration_ms} ms)
                        </span>
                        {phase.fingerprint && (
                          <span className="block break-all font-mono text-muted-foreground">
                            {phase.algorithm}: {phase.fingerprint}
                          </span>
                        )}
                      </span>
                    </div>
                  ))}
                </div>
                {diagnostics[host.id].fingerprint && (
                  <p className="mt-2 break-all font-mono text-xs">
                    {ar ? "بصمة الهدف:" : "Target fingerprint:"}{" "}
                    {diagnostics[host.id].algorithm}:{" "}
                    {diagnostics[host.id].fingerprint}
                  </p>
                )}
                <p className="mt-2 text-xs text-muted-foreground">
                  {ar
                    ? "فحص المصادقة لا يبدأ إذا كان مفتاح الخادم غير موثوق."
                    : "Authentication is never attempted when the host key is untrusted or has changed."}
                </p>
              </div>
            )}
            {expandedHistory[host.id] && (
              <div className="w-full rounded-md border p-3 sm:basis-full">
                <p className="mb-2 text-sm font-medium">
                  {ar
                    ? "تاريخ تغييرات مفاتيح الخادم"
                    : "Host key change history"}
                </p>
                {(history[host.id] || []).length ? (
                  <div className="space-y-2">
                    {history[host.id].map((event) => (
                      <div
                        key={event.id}
                        className="border-b pb-2 text-xs last:border-0"
                      >
                        <div className="flex flex-wrap justify-between gap-2">
                          <b>
                            {event.action === "rotated"
                              ? ar
                                ? "تدوير المفتاح"
                                : "Key rotated"
                              : event.action === "untrusted"
                                ? ar
                                  ? "إزالة الثقة"
                                  : "Trust removed"
                                : event.action === "ssh.host_key.probed"
                                  ? ar
                                    ? "فحص بصمة"
                                    : "Fingerprint probed"
                                  : event.action === "ssh.connection.diagnosed"
                                    ? ar
                                      ? "تشخيص اتصال"
                                      : "Connection diagnosed"
                                    : ar
                                      ? "اعتماد مفتاح"
                                      : "Key trusted"}
                          </b>
                          <time>
                            {new Date(event.created_at).toLocaleString(
                              ar ? "ar" : "en",
                            )}
                          </time>
                        </div>
                        {event.previous_fingerprint && (
                          <p className="mt-1 break-all font-mono text-muted-foreground">
                            {ar ? "السابق:" : "Previous:"}{" "}
                            {event.previous_fingerprint}
                          </p>
                        )}
                        {event.current_fingerprint && (
                          <p className="break-all font-mono text-muted-foreground">
                            {ar ? "الحالي:" : "Current:"}{" "}
                            {event.current_fingerprint}
                          </p>
                        )}
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="text-xs text-muted-foreground">
                    {ar
                      ? "لا توجد تغييرات مسجلة بعد."
                      : "No recorded key changes yet."}
                  </p>
                )}
              </div>
            )}
          </div>
        ))}
        <Alert variant="destructive">
          <ShieldAlert />
          <AlertDescription>
            {ar
              ? "البصمة المسترجعة ليست دليلاً على الهوية بمفردها. لا تعتمدها قبل مطابقتها مع بصمة يوفرها مسؤول الخادم عبر قناة مستقلة."
              : "A probed fingerprint does not prove identity by itself. Do not trust it until it matches a fingerprint supplied by the server administrator through an independent channel."}
          </AlertDescription>
        </Alert>
      </CardContent>
      <ConfirmActionDialog
        open={confirmAction !== null}
        onOpenChange={(open) => {
          if (!open) setConfirmAction(null);
        }}
        title={
          confirmAction?.kind === "trust"
            ? ar
              ? "اعتماد بصمة الخادم؟"
              : "Trust this host fingerprint?"
            : ar
              ? "إزالة الثقة من الخادم؟"
              : "Remove host trust?"
        }
        description={
          confirmAction?.kind === "trust"
            ? (ar
                ? "تأكدت من البصمة عبر قناة مستقلة: "
                : "You verified this fingerprint out of band: ") +
              (probes[confirmAction.host.id]?.fingerprint ?? "")
            : ar
              ? "ستتوقف اتصالات SSH وSFTP حتى اعتماد مفتاح جديد."
              : "SSH and SFTP connections will be blocked until a new key is trusted."
        }
        cancelLabel={ar ? "إلغاء" : "Cancel"}
        confirmLabel={
          confirmAction?.kind === "trust"
            ? ar
              ? "اعتماد البصمة"
              : "Trust fingerprint"
            : ar
              ? "إزالة الثقة"
              : "Remove trust"
        }
        onConfirm={() => void confirmPendingAction()}
        busy={Boolean(busy)}
      />
    </Card>
  );
}
