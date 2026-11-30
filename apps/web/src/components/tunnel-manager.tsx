"use client";

import { useCallback, useEffect, useState } from "react";
import {
  ArrowDownUp,
  CircleStop,
  Plus,
  RefreshCw,
  ShieldAlert,
} from "lucide-react";
import { toast } from "sonner";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";

type Tunnel = {
  id: string;
  type: "local" | "remote" | "dynamic";
  listen_host: string;
  listen_port: number;
  target_host?: string;
  target_port?: number;
  allow_public_bind?: boolean;
  state: string;
  address: string;
  started_at: string;
};
type Props = { sessionId: string; locale: "ar" | "en" };

export function TunnelManager({ sessionId, locale }: Props) {
  const ar = locale === "ar";
  const [items, setItems] = useState<Tunnel[]>([]);
  const [type, setType] = useState<Tunnel["type"]>("local");
  const [listenHost, setListenHost] = useState("127.0.0.1");
  const [listenPort, setListenPort] = useState("8080");
  const [targetHost, setTargetHost] = useState("127.0.0.1");
  const [targetPort, setTargetPort] = useState("80");
  const [allowPublic, setAllowPublic] = useState(false);
  const [busy, setBusy] = useState(false);
  const base = "/api/v1/terminal/sessions/" + sessionId + "/tunnels";

  const refresh = useCallback(async () => {
    if (!sessionId) return;
    try {
      const response = await fetch(base, { cache: "no-store" });
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error);
      setItems(Array.isArray(payload.tunnels) ? payload.tunnels : []);
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not load tunnels",
      );
    }
  }, [base, sessionId]);

  useEffect(() => {
    let alive = true;
    fetch(base, { cache: "no-store" })
      .then(async (response) => {
        const payload = await response.json();
        if (!response.ok) throw new Error(payload.error);
        return payload;
      })
      .then((payload) => {
        if (alive)
          setItems(Array.isArray(payload.tunnels) ? payload.tunnels : []);
      })
      .catch((error) => {
        if (alive)
          toast.error(
            error instanceof Error ? error.message : "Could not load tunnels",
          );
      });
    return () => {
      alive = false;
    };
  }, [base]);

  async function create() {
    setBusy(true);
    try {
      const payload = {
        type,
        listen_host: listenHost,
        listen_port: Number(listenPort),
        ...(type !== "dynamic"
          ? { target_host: targetHost, target_port: Number(targetPort) }
          : {}),
        allow_public_bind: allowPublic,
      };
      const response = await fetch(base, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      const result = await response.json();
      if (!response.ok)
        throw new Error(result.error ?? "Could not create tunnel");
      toast.success(ar ? "تم تشغيل النفق" : "Tunnel started");
      await refresh();
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not create tunnel",
      );
    } finally {
      setBusy(false);
    }
  }

  async function stop(id: string) {
    try {
      const response = await fetch(base + "/" + id, { method: "DELETE" });
      if (!response.ok) {
        const payload = await response.json().catch(() => ({}));
        throw new Error(payload.error ?? "Could not stop tunnel");
      }
      await refresh();
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not stop tunnel",
      );
    }
  }

  return (
    <Card>
      <CardHeader className="gap-1 pb-3">
        <div className="flex items-center justify-between gap-3">
          <CardTitle className="flex items-center gap-2 text-base">
            <ArrowDownUp className="size-4 text-primary" />
            {ar ? "أنفاق SSH" : "SSH tunnels"}
          </CardTitle>
          <Badge variant="outline">{items.length}/16</Badge>
        </div>
        <CardDescription>
          {ar
            ? "تمرير المنافذ عبر جلسة SSH الحالية؛ تعمل منافذ الاستماع على خادم API."
            : "Forward TCP traffic through this verified SSH session; listeners run on the API server."}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <FieldGroup className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
          <Field>
            <FieldLabel htmlFor="tunnel-type">
              {ar ? "النوع" : "Type"}
            </FieldLabel>
            <Select
              value={type}
              onValueChange={(value) => {
                const next = value as Tunnel["type"];
                setType(next);
                setListenPort(
                  next === "dynamic"
                    ? "1080"
                    : next === "remote"
                      ? "9000"
                      : "8080",
                );
                setListenHost("127.0.0.1");
              }}
            >
              <SelectTrigger id="tunnel-type">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="local">Local</SelectItem>
                <SelectItem value="remote">Remote</SelectItem>
                <SelectItem value="dynamic">SOCKS5</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel>{ar ? "عنوان الاستماع" : "Listen address"}</FieldLabel>
            <Input
              value={listenHost}
              onChange={(event) => setListenHost(event.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel>{ar ? "منفذ الاستماع" : "Listen port"}</FieldLabel>
            <Input
              type="number"
              min="1"
              max="65535"
              value={listenPort}
              onChange={(event) => setListenPort(event.target.value)}
            />
          </Field>
          {type !== "dynamic" && (
            <>
              <Field>
                <FieldLabel>{ar ? "الخادم الهدف" : "Target host"}</FieldLabel>
                <Input
                  value={targetHost}
                  onChange={(event) => setTargetHost(event.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel>{ar ? "منفذ الهدف" : "Target port"}</FieldLabel>
                <Input
                  type="number"
                  min="1"
                  max="65535"
                  value={targetPort}
                  onChange={(event) => setTargetPort(event.target.value)}
                />
              </Field>
            </>
          )}
        </FieldGroup>

        {type === "remote" && (
          <Alert variant="destructive">
            <ShieldAlert />
            <AlertTitle>
              {ar
                ? "تنبيه: كشف منفذ خارجي"
                : "Warning: public listener exposure"}
            </AlertTitle>
            <AlertDescription className="flex items-start gap-3">
              <Checkbox
                id="allow-public-tunnel"
                checked={allowPublic}
                onCheckedChange={(checked) => setAllowPublic(checked === true)}
              />
              <FieldLabel
                htmlFor="allow-public-tunnel"
                className="font-normal leading-5"
              >
                {ar
                  ? "أوافق صراحةً على كشف منفذ النفق خارج loopback. لا تفعّل ذلك إلا عند الحاجة."
                  : "I explicitly approve exposing this remote listener beyond loopback. Enable only when required."}
              </FieldLabel>
            </AlertDescription>
          </Alert>
        )}

        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            onClick={() => void create()}
            disabled={busy || !sessionId || items.length >= 16}
          >
            <Plus data-icon="inline-start" />
            {ar ? "إنشاء نفق" : "Create tunnel"}
          </Button>
          <Button size="sm" variant="outline" onClick={() => void refresh()}>
            <RefreshCw data-icon="inline-start" />
            {ar ? "تحديث" : "Refresh"}
          </Button>
          <span className="text-[11px] text-muted-foreground">
            {type === "dynamic"
              ? ar
                ? "استخدم SOCKS5 على عنوان loopback لخادم API؛ يتم الوصول للوجهات عبر خادم SSH."
                : "Use the API server loopback SOCKS5 address; destinations are reached through the SSH server."
              : type === "remote"
                ? ar
                  ? "يتم الوصول إلى الهدف من خادم API؛ ويستمع المنفذ على خادم SSH."
                  : "The API server connects to the target; the listener is created on the SSH server."
                : ar
                  ? "يتم الوصول إلى الهدف من خادم SSH؛ ويستمع المنفذ على خادم API."
                  : "The SSH server connects to the target; the listener runs on the API server."}
          </span>
        </div>

        {items.length > 0 ? (
          <div className="divide-y rounded-lg border">
            {items.map((item) => (
              <div
                key={item.id}
                className="flex flex-wrap items-center justify-between gap-3 p-3 text-xs"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex items-center gap-2">
                    <Badge variant="secondary">{item.type.toUpperCase()}</Badge>
                    <Badge variant="outline" className="text-emerald-600">
                      {item.state}
                    </Badge>
                  </div>
                  <p className="break-all font-mono">
                    {item.address}
                    {item.type !== "dynamic"
                      ? " → " + item.target_host + ":" + item.target_port
                      : " · SOCKS5"}
                  </p>
                  <p className="font-mono text-muted-foreground">{item.id}</p>
                </div>
                <Button
                  size="sm"
                  variant="destructive"
                  onClick={() => void stop(item.id)}
                >
                  <CircleStop data-icon="inline-start" />
                  {ar ? "إيقاف" : "Stop"}
                </Button>
              </div>
            ))}
          </div>
        ) : (
          <Empty className="border border-dashed py-6">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <ArrowDownUp />
              </EmptyMedia>
              <EmptyTitle>
                {ar ? "لا توجد أنفاق نشطة" : "No active tunnels"}
              </EmptyTitle>
              <EmptyDescription>
                {ar
                  ? "أنشئ نفقاً لتمرير اتصال TCP عبر هذه الجلسة."
                  : "Create a tunnel to forward TCP traffic through this session."}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
      </CardContent>
    </Card>
  );
}
