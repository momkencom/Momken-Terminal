"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Copy,
  Laptop,
  Link2,
  RefreshCw,
  ShieldCheck,
  Trash2,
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FieldLabel } from "@/components/ui/field";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { ConfirmActionDialog } from "@/components/confirm-action-dialog";
import { getAgentEnrollmentPayload, getSSHEnrollmentCandidates } from "@/lib/device-connections";

type Props = { locale: "ar" | "en"; initialHostID?: string; onAddSSHDevice: () => void };
type Enrollment = { code: string; expires_in: number; server_url: string; app_name?: string; host_id?: string };
function shellQuote(value: string) {
  return "\'" + value.replace(/\'/g, "\'\\\'\'") + "\'";
}

type AgentDevice = {
  id: string;
  name: string;
  connection_type: "ssh" | "agent" | "hybrid";
  agent_online: boolean;
  agent_last_seen_at?: string;
  hostname?: string;
  port?: number;
  auth_type?: string;
};

export function AgentManager({ locale, initialHostID = "", onAddSSHDevice }: Props) {
  const ar = locale === "ar";
  const [selectedHostID, setSelectedHostID] = useState(initialHostID);
  const [sshHosts, setSSHHosts] = useState<AgentDevice[]>([]);
  const [busy, setBusy] = useState(false);
  const [enrollment, setEnrollment] = useState<Enrollment | null>(null);
  const [devices, setDevices] = useState<AgentDevice[]>([]);
  const [loadingDevices, setLoadingDevices] = useState(true);
  const [revoking, setRevoking] = useState("");
  const [revokeTarget, setRevokeTarget] = useState<AgentDevice | null>(null);
  const refreshDevices = useCallback(async () => {
    try {
      const response = await fetch("/api/v1/hosts", { cache: "no-store" });
      if (!response.ok) throw new Error("Could not load devices");
      const items = (await response.json()) as AgentDevice[];
      setDevices(items.filter((item) => item.connection_type === "agent" || item.connection_type === "hybrid"));
      setSSHHosts(getSSHEnrollmentCandidates(items));
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not load devices",
      );
    } finally {
      setLoadingDevices(false);
    }
  }, []);
  useEffect(() => {
    void Promise.resolve().then(() => refreshDevices());
  }, [refreshDevices]);
  const serverURL = enrollment?.server_url.replace(/\/+$/, "") ?? "";
  const command = enrollment
    ? `curl -fsSL ${serverURL}/install.sh | sudo bash -s -- --token ${enrollment.code} --app-name ${shellQuote(enrollment.app_name ?? "Momken Terminal")}`
    : "";

  async function createEnrollment(hostID = selectedHostID) {
    const target = getAgentEnrollmentPayload(hostID);
    if (!target) return;
    setBusy(true);
    try {
      const response = await fetch("/api/v1/agents/enrollments", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(target),
      });
      const body = (await response.json()) as Enrollment & { error?: string };
      if (!response.ok)
        throw new Error(body.error ?? "Could not create enrollment");
      setEnrollment(body);
      toast.success(ar ? "تم إنشاء رمز الربط" : "Enrollment code created");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Enrollment failed");
    } finally {
      setBusy(false);
    }
  }

  function revokeDevice(device: AgentDevice) {
    setRevokeTarget(device);
  }

  async function confirmRevokeDevice() {
    if (!revokeTarget) return;
    const id = revokeTarget.id;
    setRevoking(id);
    try {
      const response = await fetch(`/api/v1/agents/${id}`, {
        method: "DELETE",
      });
      if (!response.ok) throw new Error("Could not revoke device");
      setDevices((items) => items.filter((item) => item.id !== id));
      setRevokeTarget(null);
      toast.success(ar ? "تم إلغاء ربط الجهاز" : "Device revoked");
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not revoke device",
      );
    } finally {
      setRevoking("");
    }
  }

  async function copyCommand() {
    if (!command) return;
    await navigator.clipboard.writeText(command);
    toast.success(ar ? "تم نسخ أمر التثبيت" : "Install command copied");
  }

  return (
    <div className="space-y-5">
      <div>
        <h2 className="text-xl font-semibold">
          {ar ? "ربط الأجهزة عبر Agent" : "Connect devices with Agent"}
        </h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {ar
            ? "اتصال صادر مشفر عبر HTTPS؛ لا تحتاج إلى فتح منفذ SSH أو إعداد عنوان IP عام للجهاز."
            : "Outbound encrypted HTTPS connection. No inbound SSH port or public device IP is required."}
        </p>
      </div>
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Laptop className="size-5" />
            {ar ? "إضافة جهاز" : "Add a device"}
          </CardTitle>
          <CardDescription>
            {ar
              ? "أضف الخادم عبر SSH أولاً، ثم اربط Agent بهوية الجهاز نفسها دون إنشاء جهاز مكرر."
              : "Save the server over SSH first, then attach Agent to that same device identity."}
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          {loadingDevices ? (
            <p className="text-sm text-muted-foreground">
              {ar ? "جارٍ تحميل خوادم SSH المحفوظة…" : "Loading saved SSH servers…"}
            </p>
          ) : sshHosts.length === 0 ? (
            <Empty className="border border-dashed py-6">
              <EmptyHeader>
                <EmptyMedia variant="icon"><Laptop /></EmptyMedia>
                <EmptyTitle>{ar ? "لا يوجد خادم SSH بعد" : "No SSH server saved yet"}</EmptyTitle>
                <EmptyDescription>
                  {ar
                    ? "أضف عنوان الخادم والمنفذ واسم المستخدم وكلمة المرور أو المفتاح الخاص أولاً."
                    : "First add the server address, SSH port, username, and password or private key."}
                </EmptyDescription>
              </EmptyHeader>
              <Button onClick={onAddSSHDevice}>
                {ar ? "إضافة خادم SSH" : "Add SSH server"}
              </Button>
              <Button variant="outline" onClick={() => { setSelectedHostID(""); void createEnrollment(""); }} disabled={busy}>
                {ar ? "ربط Agent فقط" : "Connect Agent only"}
              </Button>
            </Empty>
          ) : (
            <>
              <Field>
                <FieldLabel>{ar ? "اختر خادم SSH لربط Agent به" : "Choose the SSH server to attach Agent to"}</FieldLabel>
                <Select value={selectedHostID} onValueChange={(value) => setSelectedHostID(value ?? "")}>
                  <SelectTrigger>
                    <SelectValue placeholder={ar ? "اختر خادماً محفوظاً" : "Select a saved SSH server"} />
                  </SelectTrigger>
                  <SelectContent>
                    {sshHosts.map((host) => (
                      <SelectItem key={host.id} value={host.id}>{host.name} — {host.hostname}:{host.port}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Field>
              <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                <p className="text-xs text-muted-foreground">
                  {ar ? "رمز الربط صالح لعشر دقائق ويُستخدم مرة واحدة." : "The enrollment code expires in 10 minutes and can be used once."}
                </p>
                <Button onClick={() => void createEnrollment()} disabled={busy || !sshHosts.some((host) => host.id === selectedHostID)}>
                  {busy
                    ? (ar ? "جارٍ الإنشاء…" : "Creating…")
                    : (ar ? "إنشاء رابط تثبيت Agent" : "Generate Agent install link")}
                </Button>
                <Button variant="outline" onClick={() => { setSelectedHostID(""); void createEnrollment(""); }} disabled={busy}>
                  {ar ? "جهاز Agent مستقل" : "Standalone Agent"}
                </Button>
              </div>
            </>
          )}
        </CardContent>
      </Card>
      {enrollment && (
        <Card>
          <CardHeader>
            <div className="flex items-center justify-between gap-2">
              <CardTitle>
                {ar ? "أكمل الربط على الجهاز" : "Finish setup on your device"}
              </CardTitle>
              <Badge variant="secondary">10 min</Badge>
            </div>
            <CardDescription>
              {ar
                ? "شغّل الأمر التالي في Linux على الجهاز الذي تريد ربطه. الرمز أحادي الاستخدام."
                : "Run this command in Linux on the device you want to connect. The code can only be used once."}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <pre
              dir="ltr"
              className="overflow-x-auto whitespace-pre-wrap break-all rounded-lg bg-muted p-3 text-xs leading-6"
            >
              {command}
            </pre>
            <Button className="w-full" onClick={() => void copyCommand()}>
              <Copy data-icon="inline-start" />
              {ar ? "نسخ أمر التثبيت والربط" : "Copy install & enroll command"}
            </Button>
            <div className="flex items-start gap-2 text-xs text-muted-foreground">
              <ShieldCheck className="mt-0.5 size-4 shrink-0" />
              {ar
                ? "لا تشارك الأمر؛ يحتوي رمز ربط مؤقتاً. بعد التسجيل يحصل الجهاز على مفتاح مستقل، ويُحفظ محلياً بصلاحيات مقيدة."
                : "Do not share this command; it contains a temporary enrollment code. After registration the device receives its own credential, stored locally with restricted permissions."}
            </div>
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{ar ? "تنزيل Agent مباشرة" : "Direct Agent downloads"}</CardTitle>
          <CardDescription>
            {ar
              ? "روابط مباشرة لتنزيل نسخة Linux المناسبة لمعمارية جهازك."
              : "Direct download URLs for the matching Linux architecture."}
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-2 sm:grid-cols-2">
          <a
            className="flex min-h-11 items-center justify-center gap-2 rounded-md border px-3 text-sm font-medium hover:bg-accent"
            href="/downloads/momken-terminal-agent-linux-amd64"
            download="momken-terminal-agent-linux-amd64"
          >
            <Link2 className="size-4" /> Linux x86_64 (amd64)
          </a>
          <a
            className="flex min-h-11 items-center justify-center gap-2 rounded-md border px-3 text-sm font-medium hover:bg-accent"
            href="/downloads/momken-terminal-agent-linux-arm64"
            download="momken-terminal-agent-linux-arm64"
          >
            <Link2 className="size-4" /> Linux ARM64
          </a>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-2">
            <div>
              <CardTitle>
                {ar ? "الأجهزة المرتبطة" : "Enrolled devices"}
              </CardTitle>
              <CardDescription>
                {ar
                  ? "حالة اتصال وكلاء الأجهزة وإدارة اعتمادها."
                  : "Agent connection status and device credential management."}
              </CardDescription>
            </div>
            <Button
              size="icon"
              variant="outline"
              onClick={() => void refreshDevices()}
              aria-label={ar ? "تحديث الأجهزة" : "Refresh devices"}
            >
              <RefreshCw className="size-4" />
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-2">
          {loadingDevices ? (
            <p className="text-sm text-muted-foreground">
              {ar ? "جارٍ التحميل…" : "Loading…"}
            </p>
          ) : devices.length === 0 ? (
            <Empty className="border border-dashed py-6">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <Laptop />
                </EmptyMedia>
                <EmptyTitle>
                  {ar ? "لا توجد أجهزة مرتبطة" : "No enrolled devices"}
                </EmptyTitle>
                <EmptyDescription>
                  {ar
                    ? "أنشئ رمز ربط مؤقتاً لبدء تسجيل جهاز."
                    : "Generate a one-time enrollment code to connect a device."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            devices.map((device) => (
              <div
                key={device.id}
                className="flex items-center justify-between gap-3 rounded-lg border p-3"
              >
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium">{device.name}</p>
                  <p className="text-xs text-muted-foreground">
                    {device.agent_online
                      ? ar
                        ? "متصل الآن"
                        : "Online"
                      : ar
                        ? "غير متصل"
                        : "Offline"}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <Badge
                    variant={device.agent_online ? "default" : "secondary"}
                  >
                    {device.agent_online ? "Online" : "Offline"}
                  </Badge>
                  <Button
                    size="icon"
                    variant="ghost"
                    disabled={revoking === device.id}
                    onClick={() => revokeDevice(device)}
                    aria-label={ar ? "إلغاء ربط الجهاز" : "Revoke device"}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>
      <Card className="border-dashed">
        <CardContent className="flex items-start gap-3 pt-6 text-sm text-muted-foreground">
          <Link2 className="mt-0.5 size-4 shrink-0" />
          <div>
            <p className="font-medium text-foreground">
              {ar ? "طريقة الاتصال" : "Connection model"}
            </p>
            <p>
              {ar
                ? "الجهاز يتصل بالخادم عبر HTTPS ويستقبل المهام المصرح بها فقط. لا يتم فتح منافذ واردة على جهازك."
                : "The device connects outbound over HTTPS and receives only authorized jobs. No inbound ports are opened on your device."}
            </p>
          </div>
        </CardContent>
      </Card>
      <ConfirmActionDialog
        open={revokeTarget !== null}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null);
        }}
        title={ar ? "إلغاء اعتماد الجهاز؟" : "Revoke device access?"}
        description={
          ar
            ? "سيتم فصل قناة Agent فقط. إذا كان الجهاز هجيناً فستبقى هوية SSH والاتصال الاحتياطي كما هما."
            : "Only the Agent channel is revoked. For a hybrid device, its SSH identity and fallback remain intact."
        }
        cancelLabel={ar ? "إلغاء" : "Cancel"}
        confirmLabel={ar ? "إلغاء الاعتماد" : "Revoke device"}
        onConfirm={() => void confirmRevokeDevice()}
        busy={Boolean(revoking)}
      />
    </div>
  );
}
