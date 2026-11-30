"use client";

import {
  Activity,
  ArrowDownToLine,
  ArrowUpRight,
  CircleCheck,
  Cloud,
  HardDrive,
  Plus,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  TerminalSquare,
  Wifi,
  WifiOff,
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

export type Device = {
  id: string;
  name: string;
  hostname: string;
  port: number;
  username: string;
  auth_type: string;
  created_at: string;
  connection_type?: "ssh" | "agent";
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
  onAddDevice: () => void;
  onImport: () => void;
  onExport: () => void;
  onRefresh: () => void;
  onOpenTerminal: (id: string) => void;
};

export function DeviceOverview(props: Props) {
  const ar = props.locale === "ar";
  const agentDevices = props.devices.filter(
    (device) => device.connection_type === "agent",
  );
  const onlineAgents = agentDevices.filter((device) => device.agent_online);
  const sshDevices = props.devices.filter(
    (device) => device.connection_type !== "agent",
  );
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
      label: ar ? "اتصال Agent" : "Agent connections",
      value: onlineAgents.length,
      detail: ar
        ? agentDevices.length + " أجهزة مسجلة"
        : agentDevices.length + " enrolled devices",
      icon: Cloud,
    },
    {
      label: ar ? "اتصالات SSH" : "SSH connections",
      value: sshDevices.length,
      detail: ar ? "اتصالات مباشرة موثوقة" : "Direct trusted connections",
      icon: TerminalSquare,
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
                ? "إدارة اتصالات SSH وأجهزة Agent من مكان واحد."
                : "Manage SSH connections and Agent devices in one place."}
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
            <Button size="sm" variant="outline" onClick={props.onImport}>
              <ArrowDownToLine data-icon="inline-start" />
              {ar ? "استيراد" : "Import"}
            </Button>
            <Button size="sm" variant="outline" onClick={props.onExport}>
              <ArrowUpRight data-icon="inline-start" />
              {ar ? "تصدير" : "Export"}
            </Button>
            <Button size="sm" onClick={props.onAddDevice}>
              <Plus data-icon="inline-start" />
              {ar ? "إضافة جهاز" : "Add device"}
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
                      ? "اربط خادم SSH أو سجّل جهازاً عبر Agent لبدء استخدام مساحة العمل."
                      : "Connect an SSH host or enroll a device with Agent to get started."}
                </EmptyDescription>
              </EmptyHeader>
              {!props.devices.length && (
                <Button onClick={props.onAddDevice}>
                  <Plus data-icon="inline-start" />
                  {ar ? "إضافة جهاز" : "Add device"}
                </Button>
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
                    const online = !agent || device.agent_online;
                    return (
                      <TableRow key={device.id}>
                        <TableCell className="ps-4">
                          <div className="flex min-w-44 items-center gap-3">
                            <span className="grid size-9 shrink-0 place-items-center rounded-lg border bg-muted/50">
                              {agent ? (
                                <Cloud className="size-4 text-muted-foreground" />
                              ) : (
                                <Server className="size-4 text-muted-foreground" />
                              )}
                            </span>
                            <span className="min-w-0">
                              <span className="block truncate text-sm font-medium">
                                {device.name}
                              </span>
                              <span className="block truncate font-mono text-[11px] text-muted-foreground">
                                {agent
                                  ? "Outbound Agent"
                                  : device.hostname + ":" + device.port}
                              </span>
                            </span>
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge variant="outline">
                            {agent ? "Agent" : "SSH"}
                          </Badge>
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
                            {agent
                              ? online
                                ? ar
                                  ? "متصل"
                                  : "Online"
                                : ar
                                  ? "غير متصل"
                                  : "Offline"
                              : ar
                                ? "جاهز"
                                : "Configured"}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-sm text-muted-foreground">
                          {device.username}
                        </TableCell>
                        <TableCell className="pe-4 text-end">
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={agent && !online}
                            onClick={() => props.onOpenTerminal(device.id)}
                          >
                            <TerminalSquare data-icon="inline-start" />
                            {ar ? "فتح الطرفية" : "Open terminal"}
                          </Button>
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
                  ? "تُشفّر بيانات اعتماد SSH قبل تخزينها، وتبقى مفاتيح Agent خاصة بكل جهاز."
                  : "SSH credentials are encrypted at rest and Agent credentials remain device-specific."}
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
                  ? "استخدم SSH المباشر أو Agent عبر HTTPS دون فتح منافذ واردة."
                  : "Use direct SSH or outbound HTTPS Agent connections without opening inbound ports."}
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
