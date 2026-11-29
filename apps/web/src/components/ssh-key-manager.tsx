"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Check, Copy, KeyRound, LoaderCircle, Plus, ShieldCheck, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog";

type Locale = "ar" | "en";
type SSHKey = { id: string; name: string; key_type: string; public_key: string; fingerprint: string; created_at: string };
type CreatedKey = { key: SSHKey; private_key: string; warning: string };
type HostOption = { id: string; name: string; hostname: string; auth_type: string };

const labels = {
  en: {
    title: "SSH key vault", description: "Create and securely store keys for your server connections.", create: "Add SSH key", empty: "No SSH keys yet", emptyDesc: "Generate a new Ed25519 key or import an existing OpenSSH private key.",
    generate: "Generate new", import: "Import existing", name: "Key name", namePlaceholder: "My workstation", private: "Private key", privatePlaceholder: "Paste an OpenSSH private key", passphrase: "Key passphrase", optional: "Optional", cancel: "Cancel", save: "Save key", creating: "Saving…", generated: "SSH key created", imported: "SSH key imported", failed: "Could not save SSH key", fingerprint: "SHA-256 fingerprint", public: "Public key", copy: "Copy", copied: "Copied", delete: "Delete", deleteTitle: "Delete SSH key?", deleteDesc: "This permanently removes the encrypted private key and public key from your vault.", deleted: "SSH key deleted", deleteFailed: "Could not delete SSH key", privateTitle: "Save your private key", privateDesc: "This is the only time the private key will be displayed. Copy it now and store it somewhere safe.", privateWarning: "Anyone with this private key can authenticate as you. Never share it.", done: "I saved it", loading: "Loading SSH keys…", loadFailed: "Could not load SSH keys", type: "Key type", created: "Created", secure: "Encrypted at rest", copiedPrivate: "Private key copied", noPrivate: "Private keys are never returned by the list API.", install: "Install on host", installTitle: "Install public key", installDesc: "Add this public key to the selected server’s ~/.ssh/authorized_keys. The existing file is backed up first.", targetHost: "Target host", chooseHost: "Select a saved host", installNow: "Install key", installing: "Installing…", installed: "Public key installed", alreadyInstalled: "This public key is already installed", installFailed: "Could not install public key", backup: "Backup", noHosts: "No saved hosts are available.",
  },
  ar: {
    title: "خزنة مفاتيح SSH", description: "أنشئ مفاتيح الاتصال بالخوادم واحفظها مشفّرة بأمان.", create: "إضافة مفتاح SSH", empty: "لا توجد مفاتيح SSH بعد", emptyDesc: "أنشئ مفتاح Ed25519 جديداً أو استورد مفتاح OpenSSH خاصاً موجوداً.",
    generate: "إنشاء جديد", import: "استيراد موجود", name: "اسم المفتاح", namePlaceholder: "جهاز العمل", private: "المفتاح الخاص", privatePlaceholder: "الصق مفتاح OpenSSH الخاص", passphrase: "عبارة مرور المفتاح", optional: "اختياري", cancel: "إلغاء", save: "حفظ المفتاح", creating: "جارٍ الحفظ…", generated: "تم إنشاء مفتاح SSH", imported: "تم استيراد مفتاح SSH", failed: "تعذر حفظ مفتاح SSH", fingerprint: "بصمة SHA-256", public: "المفتاح العام", copy: "نسخ", copied: "تم النسخ", delete: "حذف", deleteTitle: "حذف مفتاح SSH؟", deleteDesc: "سيتم حذف المفتاح الخاص المشفّر والمفتاح العام نهائياً من الخزنة.", deleted: "تم حذف مفتاح SSH", deleteFailed: "تعذر حذف المفتاح", privateTitle: "احفظ مفتاحك الخاص", privateDesc: "هذه هي المرة الوحيدة التي سيظهر فيها المفتاح الخاص. انسخه الآن واحفظه في مكان آمن.", privateWarning: "يمكن لأي شخص يمتلك هذا المفتاح المصادقة بهويتك. لا تشاركه أبداً.", done: "تم الحفظ", loading: "جارٍ تحميل مفاتيح SSH…", loadFailed: "تعذر تحميل مفاتيح SSH", type: "نوع المفتاح", created: "تاريخ الإنشاء", secure: "مشفّر أثناء التخزين", copiedPrivate: "تم نسخ المفتاح الخاص", noPrivate: "لا تُعاد المفاتيح الخاصة مطلقاً عبر واجهة قائمة المفاتيح.", install: "تثبيت على خادم", installTitle: "تثبيت المفتاح العام", installDesc: "إضافة المفتاح العام إلى ~/.ssh/authorized_keys على الخادم المحدد. سيتم إنشاء نسخة احتياطية من الملف الحالي أولاً.", targetHost: "الخادم المستهدف", chooseHost: "اختر خادماً محفوظاً", installNow: "تثبيت المفتاح", installing: "جارٍ التثبيت…", installed: "تم تثبيت المفتاح العام", alreadyInstalled: "المفتاح العام مثبت مسبقاً", installFailed: "تعذر تثبيت المفتاح العام", backup: "النسخة الاحتياطية", noHosts: "لا توجد خوادم محفوظة.",
  },
} satisfies Record<Locale, Record<string, string>>;

export function SSHKeyManager({ locale }: { locale: Locale }) {
  const t = labels[locale];
  const rtl = locale === "ar";
  const [keys, setKeys] = useState<SSHKey[]>([]);
  const [hosts, setHosts] = useState<HostOption[]>([]);
  const [installTarget, setInstallTarget] = useState<SSHKey | null>(null);
  const [selectedHostID, setSelectedHostID] = useState("");
  const [installing, setInstalling] = useState(false);
  const [loading, setLoading] = useState(true);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [mode, setMode] = useState<"generate" | "import">("generate");
  const [saving, setSaving] = useState(false);
  const [created, setCreated] = useState<CreatedKey | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<SSHKey | null>(null);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    let active = true;
    fetch("/api/v1/hosts", { cache: "no-store" })
      .then(async (response) => response.ok ? await response.json() as HostOption[] : [])
      .then((items) => { if (active) setHosts(items); })
      .catch(() => { if (active) setHosts([]); });
    fetch("/api/v1/keys", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error(t.loadFailed);
        return await response.json() as SSHKey[];
      })
      .then((items) => { if (active) setKeys(items); })
      .catch(() => { if (active) toast.error(t.loadFailed); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [t.loadFailed]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    const form = new FormData(event.currentTarget);
    const payload = {
      name: String(form.get("name") ?? ""), mode,
      private_key: mode === "import" ? String(form.get("private_key") ?? "") : "",
      passphrase: mode === "import" ? String(form.get("passphrase") ?? "") : "",
    };
    try {
      const response = await fetch("/api/v1/keys", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
      const result = await response.json() as CreatedKey & { error?: string };
      if (!response.ok) throw new Error(result.error ?? t.failed);
      setKeys((current) => [result.key, ...current]);
      setDialogOpen(false);
      setCreated(result);
      toast.success(mode === "generate" ? t.generated : t.imported);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t.failed);
    } finally { setSaving(false); }
  }

  async function removeKey() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      const response = await fetch(`/api/v1/keys/${deleteTarget.id}`, { method: "DELETE" });
      if (!response.ok) throw new Error(t.deleteFailed);
      setKeys((current) => current.filter((item) => item.id !== deleteTarget.id));
      toast.success(t.deleted);
      setDeleteTarget(null);
    } catch { toast.error(t.deleteFailed); }
    finally { setDeleting(false); }
  }

  async function installKey() {
    if (!installTarget || !selectedHostID) return;
    setInstalling(true);
    try {
      const response = await fetch(`/api/v1/hosts/${selectedHostID}/keys/${installTarget.id}/install`, { method: "POST" });
      const result = await response.json() as { installed?: boolean; already_installed?: boolean; backup_path?: string; error?: string };
      if (!response.ok) throw new Error(result.error ?? t.installFailed);
      toast.success(result.already_installed ? t.alreadyInstalled : t.installed, { description: result.backup_path ? `${t.backup}: ${result.backup_path}` : undefined });
      setInstallTarget(null);
      setSelectedHostID("");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t.installFailed);
    } finally { setInstalling(false); }
  }

  async function copy(value: string, message: string) {
    try { await navigator.clipboard.writeText(value); toast.success(message); }
    catch { toast.error("Clipboard access is unavailable"); }
  }

  return (
    <div className="grid gap-4">
      <Card>
        <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3">
            <div className="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary"><KeyRound className="size-5" /></div>
            <div className="space-y-1"><CardTitle>{t.title}</CardTitle><CardDescription>{t.description}</CardDescription></div>
          </div>
          <Button onClick={() => { setMode("generate"); setDialogOpen(true); }}><Plus data-icon="inline-start" />{t.create}</Button>
        </CardHeader>
        <CardContent className="grid gap-3">
          <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-muted/30 px-3 py-2 text-xs text-muted-foreground"><ShieldCheck className="size-4 text-primary" />{t.secure}<span className="text-muted-foreground/50">·</span>{t.noPrivate}</div>
          {loading ? <div className="flex items-center gap-2 py-10 text-sm text-muted-foreground"><LoaderCircle className="size-4 animate-spin" />{t.loading}</div> : keys.length === 0 ? (
            <div className="flex min-h-64 flex-col items-center justify-center gap-3 rounded-xl border border-dashed px-5 text-center">
              <div className="grid size-12 place-items-center rounded-xl bg-muted"><KeyRound className="size-5 text-muted-foreground" /></div>
              <div className="space-y-1"><p className="font-medium">{t.empty}</p><p className="max-w-sm text-sm text-muted-foreground">{t.emptyDesc}</p></div>
              <Button variant="outline" onClick={() => setDialogOpen(true)}><Plus data-icon="inline-start" />{t.create}</Button>
            </div>
          ) : (
            <div className="grid gap-3 md:grid-cols-2">
              {keys.map((key) => (
                <div key={key.id} className="min-w-0 rounded-xl border bg-card p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2.5"><div className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted"><KeyRound className="size-4" /></div><div className="min-w-0"><p className="truncate text-sm font-semibold">{key.name}</p><p className="text-xs text-muted-foreground">{key.key_type}</p></div></div>
                    <Button variant="ghost" size="icon-sm" aria-label={t.delete} onClick={() => setDeleteTarget(key)}><Trash2 className="size-4" /></Button>
                  </div>
                  <div className="mt-4 space-y-2">
                    <div className="flex items-center justify-between gap-2"><span className="text-xs text-muted-foreground">{t.fingerprint}</span><Badge variant="secondary">{key.key_type}</Badge></div>
                    <div className="flex min-w-0 items-center gap-2 rounded-md bg-muted/60 p-2"><code dir="ltr" className="min-w-0 flex-1 truncate text-[11px]">{key.fingerprint}</code><Button variant="ghost" size="icon-xs" aria-label={t.copy} onClick={() => void copy(key.fingerprint, t.copied)}><Copy /></Button></div>
                    <div className="flex items-center justify-between gap-2"><span className="text-xs text-muted-foreground">{t.public}</span><Button variant="ghost" size="xs" onClick={() => void copy(key.public_key, t.copied)}><Copy data-icon="inline-start" />{t.copy}</Button></div>
                    <code dir="ltr" className="block truncate rounded-md border bg-background p-2 text-[10px] text-muted-foreground">{key.public_key}</code>
                    <Button variant="outline" size="sm" className="w-full" disabled={hosts.length === 0} onClick={() => { setInstallTarget(key); setSelectedHostID(""); }}><ShieldCheck data-icon="inline-start" />{t.install}</Button>
                    <p className="text-[11px] text-muted-foreground">{t.created}: {new Date(key.created_at).toLocaleDateString(locale === "ar" ? "ar" : "en")}</p>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-h-[min(90vh,760px)] overflow-y-auto sm:max-w-xl" dir={rtl ? "rtl" : "ltr"}>
          <DialogHeader><DialogTitle>{t.create}</DialogTitle><DialogDescription>{t.description}</DialogDescription></DialogHeader>
          <div className="grid grid-cols-2 gap-2 rounded-lg bg-muted p-1">
            <Button type="button" variant={mode === "generate" ? "secondary" : "ghost"} onClick={() => setMode("generate")}>{t.generate}</Button>
            <Button type="button" variant={mode === "import" ? "secondary" : "ghost"} onClick={() => setMode("import")}>{t.import}</Button>
          </div>
          <form onSubmit={submit} className="grid gap-4">
            <FieldGroup>
              <Field><FieldLabel htmlFor="ssh-key-name">{t.name}</FieldLabel><Input id="ssh-key-name" name="name" required maxLength={80} placeholder={t.namePlaceholder} /></Field>
              {mode === "import" && <>
                <Field><FieldLabel htmlFor="ssh-private-key">{t.private}</FieldLabel><Textarea id="ssh-private-key" name="private_key" required rows={7} dir="ltr" className="font-mono text-xs" placeholder={t.privatePlaceholder} /><FieldDescription>OpenSSH PEM format · 16 KiB maximum</FieldDescription></Field>
                <Field><FieldLabel htmlFor="ssh-passphrase">{t.passphrase} ({t.optional})</FieldLabel><Input id="ssh-passphrase" name="passphrase" type="password" autoComplete="off" /></Field>
              </>}
            </FieldGroup>
            <DialogFooter><Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>{t.cancel}</Button><Button type="submit" disabled={saving}>{saving && <LoaderCircle className="animate-spin" />}{saving ? t.creating : t.save}</Button></DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={!!created} onOpenChange={(open) => { if (!open) setCreated(null); }}>
        <DialogContent className="max-h-[min(90vh,760px)] overflow-y-auto sm:max-w-xl" dir={rtl ? "rtl" : "ltr"}>
          <DialogHeader><DialogTitle>{t.privateTitle}</DialogTitle><DialogDescription>{t.privateDesc}</DialogDescription></DialogHeader>
          {created && <div className="grid gap-3">
            <div className="rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-sm text-amber-800 dark:text-amber-200">{t.privateWarning}</div>
            <div className="flex items-center justify-between gap-2"><span className="text-xs font-medium">{t.private}</span><Button size="sm" variant="outline" onClick={() => void copy(created.private_key, t.copiedPrivate)}><Copy data-icon="inline-start" />{t.copy}</Button></div>
            <Textarea readOnly value={created.private_key} dir="ltr" rows={8} className="font-mono text-xs" />
            <div className="flex items-center gap-2 text-xs text-muted-foreground"><Check className="size-4 text-primary" />{created.warning}</div>
          </div>}
          <DialogFooter><Button onClick={() => setCreated(null)}>{t.done}</Button></DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={!!installTarget} onOpenChange={(open) => { if (!open) setInstallTarget(null); }}>
        <DialogContent dir={rtl ? "rtl" : "ltr"}>
          <DialogHeader><DialogTitle>{t.installTitle}</DialogTitle><DialogDescription>{t.installDesc}</DialogDescription></DialogHeader>
          <Field>
            <FieldLabel>{t.targetHost}</FieldLabel>
            <Select value={selectedHostID} onValueChange={(value) => setSelectedHostID(value ?? "")}>
              <SelectTrigger><SelectValue placeholder={t.chooseHost} /></SelectTrigger>
              <SelectContent>{hosts.map((host) => <SelectItem key={host.id} value={host.id}>{host.name} · {host.hostname}</SelectItem>)}</SelectContent>
            </Select>
            {hosts.length === 0 && <FieldDescription>{t.noHosts}</FieldDescription>}
          </Field>
          <DialogFooter><Button variant="outline" onClick={() => setInstallTarget(null)}>{t.cancel}</Button><Button disabled={!selectedHostID || installing} onClick={() => void installKey()}>{installing && <LoaderCircle className="animate-spin" />}{installing ? t.installing : t.installNow}</Button></DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={!!deleteTarget} onOpenChange={(open) => { if (!open) setDeleteTarget(null); }}>
        <AlertDialogContent dir={rtl ? "rtl" : "ltr"}>
          <AlertDialogHeader><AlertDialogTitle>{t.deleteTitle}</AlertDialogTitle><AlertDialogDescription>{t.deleteDesc}</AlertDialogDescription></AlertDialogHeader>
          <AlertDialogFooter><AlertDialogCancel disabled={deleting}>{t.cancel}</AlertDialogCancel><AlertDialogAction disabled={deleting} onClick={(event) => { event.preventDefault(); void removeKey(); }} className="bg-destructive text-white hover:bg-destructive/90">{deleting ? t.creating : t.delete}</AlertDialogAction></AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
