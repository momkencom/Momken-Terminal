"use client";

import {
  Activity,
  CircleCheck,
  Cloud,
  HardDrive,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  Wifi,
  WifiOff,
  Trash2,
  Eye,
  Pencil,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { ConfirmActionDialog } from "@/components/confirm-action-dialog";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useState } from "react";
import { getDeviceConnectionLabel, getDeviceConnectionStatus } from "@/lib/device-connections";

export type Device = {
  id: string;
  name: string;
  hostname: string;
  port: number;
  username: string;
  auth_type: string;
  created_at: string;
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
};
type Props = {
  devices: Device[];
  filteredDevices: Device[];
  loading: boolean;
  online: boolean;
  locale: "ar" | "en";
  query: string;
  onQueryChange: (value: string) => void;
  onRefresh: () => void;
  onOpenOverview: (id: string) => void;
  onDeleteDevice: (id: string) => Promise<void>;
  onRenameDevice: (id: string, name: string) => Promise<void>;
  onAddAgent: () => void;
};

export function DeviceOverview(props: Props) {
  const [deleteTarget, setDeleteTarget] = useState<Device | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [renameTarget, setRenameTarget] = useState<Device | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [renaming, setRenaming] = useState(false);
  const ar = props.locale === "ar";
  const agentDevices = props.devices.filter(
    (device) => device.connection_type === "agent" || device.connection_type === "hybrid",
  );
  const onlineAgents = agentDevices.filter((device) => device.agent_online);
  const stats = [
    {
      label: ar ? "إجمالي الأجهزة" : "Total devices",
      value: props.devices.length,
      detail: ar
        ? "الأجهزة المحفوظة في مساحة العمل"
        : "Saved in this workspace",
      icon: Server,
    },
    {
      label: ar ? "اتصال Agent النشط" : "Active Agent connections",
      value: onlineAgents.length,
      detail: ar
        ? agentDevices.length + " أجهزة تدعم Agent"
        : agentDevices.length + " devices with Agent capability",
      icon: Cloud,
    },
    {
      label: ar ? "أجهزة SSH" : "SSH-capable devices",
      value: props.devices.filter((device) => device.connection_type !== "agent").length,
      detail: ar ? "قناة اتصال SSH متاحة" : "Devices with SSH fallback",
      icon: Server,
    },
    {
      label: ar ? "حالة المنصة" : "Platform status",
      value: props.online
        ? ar
          ? "متصل"
          : "Online"
        : ar
          ? "غير متاح"
          : "Offline",
      detail: ar ? "اتصال واجهة API" : "API connectivity",
      icon: Activity,
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      {!props.online && (
        <Alert variant="destructive">
          <WifiOff />
          <AlertTitle>
            {ar ? "واجهة API غير متاحة" : "API is unavailable"}
          </AlertTitle>
          <AlertDescription>
            {ar
              ? "تعذر تحديث قائمة الأجهزة. تحقق من اتصال الخادم ثم أعد المحاولة."
              : "The device inventory could not be refreshed. Check the server connection and try again."}
          </AlertDescription>
        </Alert>
      )}
      <section
        aria-label={ar ? "ملخص الأجهزة" : "Device summary"}
        className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4"
      >
        {stats.map((stat) => {
          const Icon = stat.icon;
          return (
            <Card key={stat.label} className="gap-3 py-4 shadow-none">
              <CardHeader className="flex-row items-center justify-between gap-2 px-4">
                <CardDescription>{stat.label}</CardDescription>
                <span className="grid size-8 place-items-center rounded-lg bg-muted text-muted-foreground">
                  <Icon className="size-4" />
                </span>
              </CardHeader>
              <CardContent className="px-4">
                <div className="text-2xl font-semibold tracking-tight tabular-nums">
                  {props.loading ? (
                    <Skeleton className="h-8 w-14" />
                  ) : (
                    stat.value
                  )}
                </div>
                <p className="mt-1 text-xs text-muted-foreground">
                  {stat.detail}
                </p>
              </CardContent>
            </Card>
          );
        })}
      </section>

      <Card className="gap-0 py-0 shadow-none">
        <CardHeader className="gap-3 border-b px-4 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="min-w-0 space-y-1">
            <CardTitle>{ar ? "الأجهزة" : "Devices"}</CardTitle>
            <CardDescription>
              {ar
                ? "إدارة الأجهزة المرتبطة بحسابك عبر Connector Agent."
                : "Manage devices enrolled to your account through Connector Agent."}
            </CardDescription>
          </div>
          <CardAction className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <InputGroup className="h-9 w-full sm:w-52">
              <InputGroupAddon>
                <Search />
              </InputGroupAddon>
              <InputGroupInput
                value={props.query}
                onChange={(event) => props.onQueryChange(event.target.value)}
                placeholder={ar ? "ابحث عن جهاز…" : "Search devices…"}
              />
            </InputGroup>
            <Button
              size="sm"
              variant="outline"
              onClick={props.onRefresh}
              disabled={props.loading}
            >
              <RefreshCw
                data-icon="inline-start"
                className={props.loading ? "animate-spin" : ""}
              />
              {ar ? "تحديث" : "Refresh"}
            </Button>
            <Button size="sm" variant="outline" onClick={props.onAddAgent}>
              <Cloud data-icon="inline-start" />
              {ar ? "ربط Agent" : "Connect Agent"}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent className="p-0">
          {props.loading ? (
            <div className="space-y-3 p-4">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-12 w-full" />
              <Skeleton className="h-12 w-full" />
              <Skeleton className="h-12 w-full" />
            </div>
          ) : props.filteredDevices.length === 0 ? (
            <Empty className="m-4 min-h-64 border border-dashed">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <HardDrive />
                </EmptyMedia>
                <EmptyTitle>
                  {props.devices.length
                    ? ar
                      ? "لا توجد نتائج"
                      : "No matching devices"
                    : ar
                      ? "ابدأ بإضافة جهازك الأول"
                      : "Add your first device"}
                </EmptyTitle>
                <EmptyDescription>
                  {props.devices.length
                    ? ar
                      ? "جرّب تغيير كلمات البحث."
                      : "Try changing your search terms."
                    : ar
                      ? "أضف جهاز SSH أو اربط Agent بجهاز SSH موجود لتفعيل الاتصال الاحتياطي."
                      : "Add an SSH device or link an Agent to an existing SSH device for automatic fallback."}
                </EmptyDescription>
              </EmptyHeader>
              {!props.devices.length && (
                <div className="flex flex-wrap justify-center gap-2">
                  <Button onClick={props.onAddAgent}>
                    <Cloud data-icon="inline-start" />
                    {ar ? "ربط Agent" : "Connect Agent"}
                  </Button>
                </div>
              )}
            </Empty>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow className="bg-muted/30 hover:bg-muted/30">
                    <TableHead className="ps-4">
                      {ar ? "الجهاز" : "Device"}
                    </TableHead>
                    <TableHead>{ar ? "نوع الاتصال" : "Connection"}</TableHead>
                    <TableHead>{ar ? "الحالة" : "Status"}</TableHead>
                    <TableHead>{ar ? "المستخدم" : "User"}</TableHead>
                    <TableHead className="pe-4 text-end">
                      {ar ? "إجراء" : "Action"}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {props.filteredDevices.map((device) => {
                    const agent = device.connection_type === "agent";
                    const online = device.connection_type === "ssh" || Boolean(device.agent_online);
                    const connectionLabel = getDeviceConnectionLabel(device);
                    const connectionStatus = getDeviceConnectionStatus(device, props.locale);
                    return (
                      <TableRow key={device.id}>
                        <TableCell className="ps-4">
                          <div className="flex min-w-44 items-center gap-3">
                            <span className="grid size-9 shrink-0 place-items-center rounded-lg border bg-muted/50">
                              {agent ? <Cloud className="size-4 text-muted-foreground" /> : <Server className="size-4 text-muted-foreground" />}
                            </span>
                            <span className="min-w-0">
                              <span className="block truncate text-sm font-medium">
                                {device.name}
                              </span>
                              <span className="block truncate font-mono text-[11px] text-muted-foreground">
                                {device.hostname}:{device.port}
                              </span>
                            </span>
                          </div>
                        </TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1">
                            <Badge variant="outline">{connectionLabel}</Badge>
                            {device.connection_type === "hybrid" && <Badge variant="secondary">{ar ? "قناتان" : "Dual channel"}</Badge>}
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant={online ? "secondary" : "outline"}
                            className="gap-1.5 font-normal"
                          >
                            {online ? (
                              <Wifi className="size-3" />
                            ) : (
                              <WifiOff className="size-3" />
                            )}
                            {connectionStatus}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-sm text-muted-foreground">
                          {device.username}
                        </TableCell>
                        <TableCell className="pe-4 text-end">
                          <div className="flex items-center justify-end gap-1">
                            <Button size="icon-sm" variant="ghost" aria-label={ar ? "تغيير اسم الجهاز" : "Rename device"} title={ar ? "تغيير الاسم الظاهر فقط" : "Change display name only"} onClick={() => { setRenameTarget(device); setRenameValue(device.name); }}><Pencil className="size-4" /></Button>
                            <Button size="icon-sm" variant="ghost" aria-label={ar ? "نظرة عامة" : "Overview"} onClick={() => props.onOpenOverview(device.id)}><Eye className="size-4" /></Button>
                            <Button size="icon-sm" variant="ghost" className="text-destructive hover:text-destructive" aria-label={ar ? "حذف الجهاز" : "Delete device"} onClick={() => setDeleteTarget(device)}><Trash2 className="size-4" /></Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>
      <Dialog open={renameTarget !== null} onOpenChange={(open) => { if (!open && !renaming) setRenameTarget(null); }}>
        <DialogContent dir={ar ? "rtl" : "ltr"}>
          <DialogHeader>
            <DialogTitle>{ar ? "تغيير اسم الجهاز" : "Rename device"}</DialogTitle>
            <DialogDescription>{ar ? "غيّر الاسم المعروض في قائمة Devices فقط. لن تتغير هوية الجهاز أو عنوان الخادم أو إعدادات الاتصال." : "Change only the label shown in the Devices list. Device identity, server address and connection settings will remain unchanged."}</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <label htmlFor="device-display-name" className="text-sm font-medium">{ar ? "اسم الجهاز" : "Device name"}</label>
            <Input id="device-display-name" value={renameValue} onChange={(event) => setRenameValue(event.target.value)} maxLength={100} autoFocus />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenameTarget(null)} disabled={renaming}>{ar ? "إلغاء" : "Cancel"}</Button>
            <Button disabled={renaming || !renameValue.trim() || renameValue.trim() === renameTarget?.name} onClick={async () => { if (!renameTarget) return; setRenaming(true); try { await props.onRenameDevice(renameTarget.id, renameValue.trim()); setRenameTarget(null); } finally { setRenaming(false); } }}>{renaming ? (ar ? "جارٍ الحفظ…" : "Saving…") : (ar ? "حفظ الاسم" : "Save name")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <ConfirmActionDialog open={deleteTarget !== null} onOpenChange={(open) => { if (!open) setDeleteTarget(null); }} title={ar ? "حذف الجهاز؟" : "Delete device?"} description={ar ? "سيتم حذف بيانات الاتصال واعتماد Agent لهذا الجهاز. أغلق جلسات الطرفية النشطة أولاً." : "This removes the saved connection and Agent enrollment. Close active terminal sessions first."} cancelLabel={ar ? "إلغاء" : "Cancel"} confirmLabel={ar ? "حذف الجهاز" : "Delete device"} busy={deleting} onConfirm={async () => { if (!deleteTarget) return; setDeleting(true); try { await props.onDeleteDevice(deleteTarget.id); setDeleteTarget(null); } finally { setDeleting(false); } }} />
      <div className="grid gap-3 lg:grid-cols-2">
        <Card className="shadow-none">
          <CardContent className="flex items-start gap-3 p-4">
            <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted">
              <ShieldCheck className="size-4" />
            </span>
            <div className="min-w-0">
              <p className="text-sm font-medium">
                {ar ? "حماية بيانات الاعتماد" : "Credential protection"}
              </p>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                {ar
                  ? "يحصل كل جهاز على اعتماد مستقل وآمن بعد إتمام الربط."
                  : "Each device receives its own secure credential after enrollment."}
              </p>
            </div>
            <Badge variant="secondary" className="ms-auto shrink-0">
              <CircleCheck className="me-1 size-3" />
              {ar ? "مفعّل" : "Enabled"}
            </Badge>
          </CardContent>
        </Card>
        <Card className="shadow-none">
          <CardContent className="flex items-start gap-3 p-4">
            <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted">
              <Activity className="size-4" />
            </span>
            <div className="min-w-0">
              <p className="text-sm font-medium">
                {ar ? "اتصال الأجهزة" : "Device connectivity"}
              </p>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                {ar
                  ? "يتصل Agent بالخدمة عبر HTTPS الصادر دون الحاجة لفتح منافذ واردة."
                  : "Agent connects over outbound HTTPS without opening inbound ports."}
              </p>
            </div>
            <Badge
              variant={props.online ? "secondary" : "outline"}
              className="ms-auto shrink-0"
            >
              {props.online
                ? ar
                  ? "متاح"
                  : "Available"
                : ar
                  ? "غير متاح"
                  : "Unavailable"}
            </Badge>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
