"use client";

import { useState } from "react";
import { Fingerprint, ShieldAlert, ShieldCheck, RefreshCw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

type Host = { id: string; name: string; hostname: string; port: number; trusted_host_key_fingerprint?: string };
type Locale = "ar" | "en";
type Probe = { algorithm: string; fingerprint: string; public_key: string; status: "untrusted" };

export function HostKeyManager({ hosts, locale }: { hosts: Host[]; locale: Locale }) {
  const [probes, setProbes] = useState<Record<string, Probe>>({});
  const [trusted, setTrusted] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState<string | null>(null);
  const ar = locale === "ar";
  async function probe(host: Host) {
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/host-key/probe`, { method: "POST" });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Probe failed");
      setProbes((old) => ({ ...old, [host.id]: data }));
      toast.success(ar ? "تم جلب البصمة؛ قارنها بمصدر موثوق قبل الاعتماد" : "Fingerprint retrieved. Verify it out of band before trusting.");
    } catch (error) { toast.error(error instanceof Error ? error.message : "Probe failed"); }
    finally { setBusy(null); }
  }
  async function trust(host: Host) {
    const probeData = probes[host.id];
    if (!probeData) return;
    if (!window.confirm((ar ? "هل تحققت من هذه البصمة عبر قناة مستقلة؟\n" : "Have you verified this fingerprint through an independent channel?\n") + probeData.fingerprint)) return;
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/host-key/trust`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ public_key: probeData.public_key, fingerprint: probeData.fingerprint }) });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Trust failed");
      setTrusted((old) => ({ ...old, [host.id]: probeData.fingerprint }));
      toast.success(ar ? "تم اعتماد مفتاح الخادم" : "Host key trusted");
    } catch (error) { toast.error(error instanceof Error ? error.message : "Trust failed"); }
    finally { setBusy(null); }
  }
  async function untrust(host: Host) {
    if (!window.confirm(ar ? "إزالة الثقة ستمنع اتصالات SSH وSFTP حتى اعتماد مفتاح جديد. متابعة؟" : "Removing trust blocks SSH and SFTP until a new key is trusted. Continue?")) return;
    setBusy(host.id);
    try {
      const response = await fetch(`/api/v1/hosts/${host.id}/host-key`, { method: "DELETE" });
      if (!response.ok) throw new Error("Could not remove trust");
      setTrusted((old) => { const next = { ...old }; delete next[host.id]; return next; });
      setProbes((old) => { const next = { ...old }; delete next[host.id]; return next; });
      toast.success(ar ? "تمت إزالة الثقة" : "Trust removed");
    } catch (error) { toast.error(error instanceof Error ? error.message : "Request failed"); }
    finally { setBusy(null); }
  }
  return <Card>
    <CardHeader>
      <CardTitle className="flex items-center gap-2"><Fingerprint className="size-5" />{ar ? "هوية خوادم SSH" : "SSH host identity"}</CardTitle>
      <CardDescription>{ar ? "اجلب بصمة المفتاح ثم تحقق منها عبر قناة مستقلة قبل اعتمادها. أي تغيير لاحق سيُرفض." : "Retrieve a fingerprint, verify it through an independent channel, then trust it. Any later key change is rejected."}</CardDescription>
    </CardHeader>
    <CardContent className="space-y-3">
      {!hosts.length && <p className="text-sm text-muted-foreground">{ar ? "أضف خادماً أولاً." : "Add a host first."}</p>}
      {hosts.map((host) => <div key={host.id} className="flex flex-col gap-3 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2"><span className="text-sm font-medium">{host.name}</span>{(trusted[host.id] || host.trusted_host_key_fingerprint) ? <Badge><ShieldCheck className="size-3" />{ar ? "مفتاح موثوق" : "Trusted"}</Badge> : <Badge variant="outline"><ShieldAlert className="size-3" />{ar ? "غير متحقق" : "Not verified"}</Badge>}</div>
          <p className="font-mono text-xs text-muted-foreground">{host.hostname}:{host.port}</p>
          {(probes[host.id] || trusted[host.id]) && <p className="break-all font-mono text-xs">{trusted[host.id] || host.trusted_host_key_fingerprint || probes[host.id]?.fingerprint}</p>}
          {probes[host.id] && !trusted[host.id] && !host.trusted_host_key_fingerprint && !host.trusted_host_key_fingerprint && <p className="text-xs text-muted-foreground">{probes[host.id].algorithm} · {ar ? "لم يتم اعتماد المفتاح بعد" : "Not trusted yet"}</p>}
        </div>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="outline" disabled={busy === host.id} onClick={() => probe(host)}><RefreshCw className="size-3.5" />{ar ? "جلب البصمة" : "Probe key"}</Button>
          {probes[host.id] && !trusted[host.id] && !host.trusted_host_key_fingerprint && !host.trusted_host_key_fingerprint && <Button size="sm" disabled={busy === host.id} onClick={() => trust(host)}><ShieldCheck className="size-3.5" />{ar ? "اعتماد/استبدال بعد التحقق" : "Trust / replace after verification"}</Button>}
          {(trusted[host.id] || host.trusted_host_key_fingerprint) && <Button size="sm" variant="destructive" disabled={busy === host.id} onClick={() => untrust(host)}><Trash2 className="size-3.5" />{ar ? "إزالة الثقة" : "Remove trust"}</Button>}
        </div>
      </div>)}
      <p className="text-xs text-muted-foreground">{ar ? "تنبيه: البصمة المسترجعة ليست دليلاً على الهوية بمفردها. لا تعتمدها قبل مطابقتها مع بصمة يوفرها مسؤول الخادم عبر قناة مستقلة." : "Warning: a probed fingerprint does not prove identity by itself. Do not trust it until it matches a fingerprint supplied by the server administrator through an independent channel."}</p>
    </CardContent>
  </Card>;
}
