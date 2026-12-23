/* eslint-disable @next/next/no-img-element */
"use client";

import { usesAgentTransport } from "@/lib/device-connections";
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import {
  ArrowLeft,
  Code2,
  Download,
  HardDrive,
  Eye,
  File,
  Folder,
  FolderPlus,
  FolderOpen,
  Home,
  Pencil,
  RefreshCw,
  Save,
  Server,
  X,
  Trash2,
  Upload,
  Link2,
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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Empty,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { MonacoFileEditor } from "@/components/monaco-file-editor";
import { ConfirmActionDialog } from "@/components/confirm-action-dialog";
import { useTheme } from "next-themes";
import { previewKind } from "@/lib/editor-language";

type Host = {
  id: string;
  name: string;
  hostname: string;
  username: string;
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
};
type Entry = {
  name: string;
  path: string;
  is_dir: boolean;
  size: number;
  modified_at: string;
};
type Locale = "ar" | "en";
type Action = "mkdir" | "rename" | null;
type EditorState = { entry: Entry; content: string; version: string };
type PreviewState = { entry: Entry; url: string; kind: "image" | "pdf" } | null;
const labels = {
  en: {
    title: "Remote files",
    description:
      "Browse and manage files over verified SSH or outbound Agent connections.",
    host: "Device",
    choose: "Select a device",
    refresh: "Refresh",
    name: "Name",
    size: "Size",
    modified: "Modified",
    directory: "Folder",
    file: "File",
    empty: "This directory is empty.",
    selectHost: "Choose a saved host to browse its files.",
    error: "Could not load remote files",
    trust:
      "Direct SSH requires a trusted host key; Agent devices must be online.",
    newFolder: "New folder",
    upload: "Upload",
    download: "Download",
    shareLink: "Create one-time link",
    linkCreated: "One-time download link copied.",
    linkExpiry: "Link validity",
    rename: "Rename",
    remove: "Delete",
    folderName: "Folder name",
    newName: "New name",
    cancel: "Cancel",
    create: "Create",
    save: "Save",
    deleteConfirm: "Delete this item?",
    deleteDesc: "This operation cannot be undone.",
    failed: "Operation failed",
    done: "Operation completed",
    uploadLimit:
      "Maximum upload size is 200 MiB per file for both Agent and SSH devices.",
    edit: "Edit",
    editorTitle: "Text editor",
    editorHint:
      "UTF-8 text files up to 2 MiB. Each save creates a server-side backup.",
    conflict: "This file changed remotely. Reload before saving.",
    saved: "File saved; backup created.",
    saving: "Saving…",
    reload: "Reload file",
    preview: "Preview",
    close: "Close",
  },
  ar: {
    title: "الملفات البعيدة",
    description: "تصفح وإدارة الملفات عبر SSH موثّق أو اتصال Agent صادر.",
    host: "الجهاز",
    choose: "اختر جهازاً",
    refresh: "تحديث",
    name: "الاسم",
    size: "الحجم",
    modified: "آخر تعديل",
    directory: "مجلد",
    file: "ملف",
    empty: "هذا المجلد فارغ.",
    selectHost: "اختر خادماً محفوظاً لتصفح ملفاته.",
    error: "تعذر تحميل الملفات البعيدة",
    trust: "يتطلب SSH المباشر مفتاحاً موثوقاً، ويجب أن يكون جهاز Agent متصلاً.",
    newFolder: "مجلد جديد",
    upload: "رفع ملف",
    download: "تنزيل",
    shareLink: "إنشاء رابط تنزيل لمرة واحدة",
    linkCreated: "تم نسخ رابط التنزيل لمرة واحدة.",
    linkExpiry: "صلاحية الرابط",
    rename: "إعادة تسمية",
    remove: "حذف",
    folderName: "اسم المجلد",
    newName: "الاسم الجديد",
    cancel: "إلغاء",
    create: "إنشاء",
    save: "حفظ",
    deleteConfirm: "هل تريد حذف هذا العنصر؟",
    deleteDesc: "لا يمكن التراجع عن هذه العملية.",
    failed: "فشلت العملية",
    done: "اكتملت العملية",
    uploadLimit:
      "الحد الأقصى لرفع الملفات 200 ميجابايت لكل ملف عبر Agent وSSH.",
    edit: "تحرير",
    editorTitle: "محرر النصوص",
    editorHint:
      "ملفات UTF-8 حتى 2 ميجابايت. ينشئ كل حفظ نسخة احتياطية على الخادم.",
    conflict: "تم تعديل الملف على الخادم. أعد تحميله قبل الحفظ.",
    saved: "تم حفظ الملف وإنشاء نسخة احتياطية.",
    saving: "جارٍ الحفظ…",
    reload: "إعادة تحميل الملف",
    preview: "معاينة",
    close: "إغلاق",
  },
};
function formatSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / 1024,
    index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index++;
  }
  return `${value.toFixed(1)} ${units[index]}`;
}

export function FileBrowser({
  hosts,
  locale,
  onBack,
  initialHostID = "",
}: {
  hosts: Host[];
  locale: Locale;
  onBack?: () => void;
  initialHostID?: string;
}) {
  const t = labels[locale];
  const [hostID, setHostID] = useState(initialHostID);
  const [remotePath, setRemotePath] = useState(".");
  const [entries, setEntries] = useState<Entry[]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [action, setAction] = useState<Action>(null);
  const [target, setTarget] = useState<Entry | null>(null);
  const [name, setName] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<Entry | null>(null);
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [editorTabs, setEditorTabs] = useState<EditorState[]>([]);
  const [preview, setPreview] = useState<PreviewState>(null);
  const [linkExpiryMinutes, setLinkExpiryMinutes] = useState(30);
  const [editorLoading, setEditorLoading] = useState(false);
  const [editorSaving, setEditorSaving] = useState(false);
  const uploadRef = useRef<HTMLInputElement>(null);
  const { resolvedTheme } = useTheme();
  const selectedHost = hosts.find((host) => host.id === hostID);
  const parts = useMemo(
    () => (remotePath === "." ? [] : remotePath.split("/").filter(Boolean)),
    [remotePath],
  );
  const load = useCallback(
    async (id: string, pathValue: string) => {
      if (!id) return;
      setLoading(true);
      setError("");
      try {
        const response = await fetch(
          `/api/v1/hosts/${encodeURIComponent(id)}/files?path=${encodeURIComponent(pathValue)}`,
          { cache: "no-store" },
        );
        const result = await response.json();
        if (!response.ok) throw new Error(result.error ?? t.error);
        setRemotePath(result.path);
        setEntries(result.entries ?? []);
      } catch (reason) {
        const message = reason instanceof Error ? reason.message : t.error;
        setError(message);
        setEntries([]);
        toast.error(t.error, { description: message });
      } finally {
        setLoading(false);
      }
    },
    [t.error],
  );
  useEffect(() => {
    if (!initialHostID) return;
    void Promise.resolve().then(() => {
      setHostID(initialHostID);
      setRemotePath(".");
      void load(initialHostID, ".");
    });
  }, [initialHostID, load]);

  function goTo(next: string) {
    setRemotePath(next);
    void load(hostID, next);
  }
  function parentPath() {
    if (!parts.length) return;
    goTo(
      parts.slice(0, -1).join("/") || (remotePath.startsWith("/") ? "/" : "."),
    );
  }
  function openAction(next: Exclude<Action, null>, entry?: Entry) {
    setTarget(entry ?? null);
    setName(next === "rename" ? (entry?.name ?? "") : "");
    setAction(next);
  }
  async function submitAction(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!hostID || !name.trim()) return;
    setBusy(true);
    try {
      const endpoint = action === "mkdir" ? "mkdir" : "rename";
      const payload =
        action === "mkdir"
          ? {
              path: `${remotePath === "." ? "" : remotePath.replace(/\/$/, "")}/${name.trim()}`.replace(
                /^\//,
                remotePath.startsWith("/") ? "/" : "",
              ),
            }
          : {
              old_path: target?.path,
              new_path: `${target?.path.slice(0, target?.path.lastIndexOf("/") + 1) ?? ""}${name.trim()}`,
            };
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files/${endpoint}`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        },
      );
      const result = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(result.error ?? t.failed);
      toast.success(t.done);
      setAction(null);
      await load(hostID, remotePath);
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    } finally {
      setBusy(false);
    }
  }
  async function uploadFile(file?: globalThis.File) {
    if (!file || !hostID) return;
    const limit = 200 * 1024 * 1024;
    if (file.size > limit) {
      toast.error(t.uploadLimit);
      return;
    }
    const data = new FormData();
    data.append("path", remotePath);
    data.append("file", file);
    setBusy(true);
    try {
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files/upload`,
        { method: "POST", body: data },
      );
      const result = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(result.error ?? t.failed);
      toast.success(t.done);
      await load(hostID, remotePath);
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    } finally {
      setBusy(false);
      if (uploadRef.current) uploadRef.current.value = "";
    }
  }
  async function downloadFile(entry: Entry) {
    try {
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files/download?path=${encodeURIComponent(entry.path)}`,
      );
      if (!response.ok) {
        const result = await response.json().catch(() => ({}));
        throw new Error(result.error ?? t.failed);
      }
      const blob = await response.blob();
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = entry.name;
      anchor.click();
      URL.revokeObjectURL(url);
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    }
  }
  async function createShareLink(entry: Entry) {
    if (!hostID || busy) return;
    setBusy(true);
    try {
      const response = await fetch(`/api/v1/hosts/${encodeURIComponent(hostID)}/files/share-link`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ path: entry.path, expires_minutes: linkExpiryMinutes }),
      });
      const result = await response.json().catch(() => ({})) as { url?: string; error?: string; expires_at?: string };
      if (!response.ok || !result.url) throw new Error(result.error ?? t.failed);
      await navigator.clipboard.writeText(result.url);
      toast.success(t.linkCreated, { description: result.expires_at ? new Date(result.expires_at).toLocaleString(locale === "ar" ? "ar-YE" : "en-US") : undefined });
    } catch (reason) {
      toast.error(t.failed, { description: reason instanceof Error ? reason.message : t.failed });
    } finally { setBusy(false); }
  }

  async function openEditor(entry: Entry) {
    setEditorLoading(true);
    try {
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files/edit?path=${encodeURIComponent(entry.path)}`,
        { cache: "no-store" },
      );
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? t.failed);
      const next = {
        entry,
        content: result.content ?? "",
        version: result.version,
      };
      setEditorTabs((current) =>
        current.some((tab) => tab.entry.path === entry.path)
          ? current.map((tab) => (tab.entry.path === entry.path ? next : tab))
          : [...current, next],
      );
      setEditor(next);
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    } finally {
      setEditorLoading(false);
    }
  }
  async function saveEditor() {
    if (!editor) return;
    setEditorSaving(true);
    try {
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files/edit`,
        {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            path: editor.entry.path,
            version: editor.version,
            content: editor.content,
          }),
        },
      );
      const result = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(result.error ?? t.failed);
      const updated = { ...editor, version: result.version };
      setEditor(updated);
      setEditorTabs((current) =>
        current.map((tab) =>
          tab.entry.path === editor.entry.path ? updated : tab,
        ),
      );
      toast.success(t.saved, { description: result.backup });
      await load(hostID, remotePath);
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    } finally {
      setEditorSaving(false);
    }
  }
  async function previewFile(entry: Entry) {
    const kind = previewKind(entry.name);
    if (!kind) return;
    try {
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files/download?path=${encodeURIComponent(entry.path)}`,
      );
      if (!response.ok) {
        const result = await response.json().catch(() => ({}));
        throw new Error(result.error ?? t.failed);
      }
      const blob = await response.blob();
      if (blob.size > 25 * 1024 * 1024)
        throw new Error("Preview exceeds 25 MiB");
      const url = URL.createObjectURL(blob);
      setPreview((current) => {
        if (current) URL.revokeObjectURL(current.url);
        return { entry, url, kind };
      });
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    }
  }
  function closePreview() {
    if (preview) URL.revokeObjectURL(preview.url);
    setPreview(null);
  }
  function closeEditorTab(filePath: string) {
    setEditorTabs((current) => {
      const next = current.filter((tab) => tab.entry.path !== filePath);
      if (editor?.entry.path === filePath) setEditor(next[0] ?? null);
      return next;
    });
  }
  async function deleteFile() {
    if (!deleteTarget) return;
    setBusy(true);
    try {
      const response = await fetch(
        `/api/v1/hosts/${encodeURIComponent(hostID)}/files?path=${encodeURIComponent(deleteTarget.path)}`,
        { method: "DELETE" },
      );
      if (!response.ok) {
        const result = await response.json().catch(() => ({}));
        throw new Error(result.error ?? t.failed);
      }
      toast.success(t.done);
      setDeleteTarget(null);
      await load(hostID, remotePath);
    } catch (reason) {
      toast.error(t.failed, {
        description: reason instanceof Error ? reason.message : t.failed,
      });
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card className="fixed inset-0 z-50 flex flex-col overflow-hidden rounded-none border-0 bg-background p-2 sm:p-4">
      <CardHeader className="shrink-0 gap-4 border-b bg-card sm:flex-row sm:items-center sm:justify-between">
        <div className="flex min-w-0 items-center gap-3">
          {onBack && <Button type="button" size="icon" variant="outline" onClick={onBack} aria-label={locale === "ar" ? "رجوع للأجهزة" : "Back to devices"}><ArrowLeft className="size-4" /></Button>}
          <div className="min-w-0 space-y-1">
          <CardTitle>{t.title}</CardTitle>
          <CardDescription>{t.description}</CardDescription>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="w-full min-w-48 sm:w-64">
            <Select
              value={hostID}
              onValueChange={(value) => {
                const next = value ?? "";
                setHostID(next);
                setRemotePath(".");
                setEntries([]);
                setError("");
                if (next) void load(next, ".");
              }}
            >
              <SelectTrigger aria-label={t.host}>
                <SelectValue placeholder={t.choose} />
              </SelectTrigger>
              <SelectContent>
                {hosts.map((host) => (
                  <SelectItem key={host.id} value={host.id}>
                    {host.name} ·{" "}
                    {usesAgentTransport(host) ? "Agent" : host.hostname}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <Button
            variant="outline"
            size="icon"
            aria-label={t.refresh}
            disabled={!hostID || loading || busy}
            onClick={() => void load(hostID, remotePath)}
          >
            <RefreshCw className={`size-4 ${loading ? "animate-spin" : ""}`} />
          </Button>
        </div>
      </CardHeader>
      <CardContent className="min-h-0 flex-1 space-y-4 overflow-auto">
        {!hostID ? (
          <Empty className="min-h-64 border border-dashed">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <Server className="size-5" />
              </EmptyMedia>
              <EmptyTitle>
                {hosts.length
                  ? t.selectHost
                  : locale === "ar"
                    ? "أضف خادماً أولاً."
                    : "Add a device first."}
              </EmptyTitle>
            </EmptyHeader>
          </Empty>
        ) : (
          <>
            <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-muted/30 px-3 py-2 text-sm">
              <Button
                variant="ghost"
                size="sm"
                className="h-7 px-2"
                onClick={() => goTo(".")}
                aria-label={locale === "ar" ? "مجلد المستخدم" : "User home"}
              >
                <Home className="size-3.5" />
              </Button>
              <Button variant="ghost" size="sm" className="h-7 px-2" onClick={() => goTo("/")} aria-label={locale === "ar" ? "جذر نظام الملفات" : "Filesystem root"}><HardDrive className="size-3.5" /><span className="text-xs">/</span></Button>
              {parts.map((part, index) => (
                <span
                  key={`${index}-${part}`}
                  className="flex items-center gap-1 text-muted-foreground"
                >
                  <span>/</span>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-7 px-1.5 text-foreground"
                    onClick={() =>
                      goTo(
                        `${remotePath.startsWith("/") ? "/" : ""}${parts.slice(0, index + 1).join("/")}`,
                      )
                    }
                  >
                    {part}
                  </Button>
                </span>
              ))}
              <Badge
                variant="outline"
                className="ms-auto max-w-full truncate font-mono"
              >
                {remotePath}
              </Badge>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <label className="flex items-center gap-2 text-xs text-muted-foreground">{t.linkExpiry}<select aria-label={t.linkExpiry} value={linkExpiryMinutes} onChange={(event) => setLinkExpiryMinutes(Number(event.target.value))} className="h-9 rounded-lg border bg-background px-2 text-xs"><option value={30}>30 min</option><option value={60}>1 hour</option><option value={120}>2 hours</option><option value={1440}>24 hours</option></select></label>
              <Button
                size="sm"
                variant="outline"
                disabled={busy || loading}
                onClick={() => openAction("mkdir")}
              >
                <FolderPlus className="size-4" />
                {t.newFolder}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy || loading}
                onClick={() => uploadRef.current?.click()}
              >
                <Upload className="size-4" />
                {t.upload}
              </Button>
              <Input
                ref={uploadRef}
                type="file"
                className="hidden"
                onChange={(event) => void uploadFile(event.target.files?.[0])}
              />
            </div>
            {loading ? (
              <div className="space-y-2">
                {[1, 2, 3, 4].map((n) => (
                  <Skeleton key={n} className="h-11 w-full" />
                ))}
              </div>
            ) : error ? (
              <div className="rounded-lg border border-destructive/30 bg-destructive/5 p-4 text-sm text-destructive">
                {error}
                <p className="mt-2 text-xs">{t.trust}</p>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t.name}</TableHead>
                    <TableHead className="w-24">{t.size}</TableHead>
                    <TableHead className="hidden sm:table-cell">
                      {t.modified}
                    </TableHead>
                    <TableHead className="w-24">
                      {locale === "ar" ? "النوع" : "Type"}
                    </TableHead>
                    <TableHead className="w-36" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {parts.length > 0 && (
                    <TableRow>
                      <TableCell>
                        <Button type="button" variant="ghost" className="h-auto justify-start px-0 py-0 font-medium" onClick={parentPath}>
                          ..
                        </Button>
                      </TableCell>
                      <TableCell>—</TableCell>
                      <TableCell className="hidden sm:table-cell">—</TableCell>
                      <TableCell>—</TableCell>
                      <TableCell />
                    </TableRow>
                  )}
                  {entries.map((entry) => (
                    <TableRow key={entry.path}>
                      <TableCell>
                        <span className="flex items-center gap-2">
                          <span className="grid size-7 place-items-center rounded-md bg-muted">
                            {entry.is_dir ? (
                              <Folder className="size-4 text-primary" />
                            ) : (
                              <File className="size-4 text-muted-foreground" />
                            )}
                          </span>
                          {entry.is_dir ? (
                            <Button
                              type="button"
                              variant="ghost"
                              className="h-auto min-w-0 justify-start truncate px-0 py-0 font-medium"
                              onClick={() => goTo(entry.path)}
                            >
                              {entry.name}
                            </Button>
                          ) : (
                            <span className="truncate font-medium">{entry.name}</span>
                          )}
                        </span>
                      </TableCell>
                      <TableCell className="text-xs tabular-nums text-muted-foreground">
                        {entry.is_dir ? "—" : formatSize(entry.size)}
                      </TableCell>
                      <TableCell className="hidden sm:table-cell text-xs text-muted-foreground">
                        {new Date(entry.modified_at).toLocaleString(
                          locale === "ar" ? "ar-YE" : "en-US",
                        )}
                      </TableCell>
                      <TableCell>
                        <Badge variant="secondary">
                          {entry.is_dir ? t.directory : t.file}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <div
                          className="flex max-w-36 flex-wrap items-center justify-end gap-1"
                          onClick={(event) => event.stopPropagation()}
                        >
                          {!entry.is_dir && previewKind(entry.name) && (
                            <Button
                              size="icon-xs"
                              variant="ghost"
                              aria-label={t.preview}
                              title={t.preview}
                              onClick={() => void previewFile(entry)}
                            >
                              <Eye />
                            </Button>
                          )}
                          {!entry.is_dir && (
                            <Button
                              size="icon-xs"
                              variant="ghost"
                              aria-label={t.edit}
                              title={t.edit}
                              onClick={() => void openEditor(entry)}
                            >
                              <Code2 />
                            </Button>
                          )}
                          {!entry.is_dir && (
                            <Button
                              size="icon-xs"
                              variant="ghost"
                              aria-label={t.download}
                              title={t.download}
                              onClick={() => void downloadFile(entry)}
                            >
                              <Download />
                            </Button>
                          )}
                          {!entry.is_dir && (
                            <Button size="icon-xs" variant="ghost" aria-label={t.shareLink} title={t.shareLink} disabled={busy} onClick={() => void createShareLink(entry)}><Link2 /></Button>
                          )}
                          <Button
                            size="icon-xs"
                            variant="ghost"
                            aria-label={t.rename}
                            title={t.rename}
                            onClick={() => openAction("rename", entry)}
                          >
                            <Pencil />
                          </Button>
                          <Button
                            size="icon-xs"
                            variant="ghost"
                            className="text-destructive hover:text-destructive"
                            aria-label={t.remove}
                            title={t.remove}
                            onClick={() => setDeleteTarget(entry)}
                          >
                            <Trash2 />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                  {!entries.length && (
                    <TableRow>
                      <TableCell colSpan={5} className="p-3">
                        <Empty className="border-0 py-8">
                          <EmptyHeader>
                            <EmptyMedia variant="icon">
                              <FolderOpen className="size-5" />
                            </EmptyMedia>
                            <EmptyTitle>{t.empty}</EmptyTitle>
                          </EmptyHeader>
                        </Empty>
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            )}
            {selectedHost && (
              <p className="text-xs text-muted-foreground">
                {usesAgentTransport(selectedHost)
                  ? selectedHost.name + " · Agent File System"
                  : selectedHost.username +
                    "@" +
                    selectedHost.hostname +
                    " · SFTP"}
              </p>
            )}
          </>
        )}
      </CardContent>
      <Dialog
        open={preview !== null}
        onOpenChange={(open) => {
          if (!open) closePreview();
        }}
      >
        <DialogContent className="flex max-h-[92vh] w-[min(96vw,1100px)] flex-col sm:max-w-5xl">
          <DialogHeader>
            <DialogTitle>{preview?.entry.name}</DialogTitle>
            <DialogDescription>{preview?.entry.path}</DialogDescription>
          </DialogHeader>
          {preview?.kind === "image" && (
            <div className="grid min-h-64 flex-1 place-items-center overflow-auto rounded-md bg-muted/30 p-2">
              <img
                src={preview.url}
                alt={preview.entry.name}
                className="max-h-[68vh] max-w-full object-contain"
              />
            </div>
          )}
          {preview?.kind === "pdf" && (
            <iframe
              src={preview.url}
              title={preview.entry.name}
              className="h-[70vh] w-full rounded-md border"
            />
          )}
          <DialogFooter>
            <Button variant="outline" onClick={closePreview}>
              {t.close}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog
        open={editor !== null || editorLoading}
        onOpenChange={(open) => {
          if (!open && !editorSaving) {
            setEditor(null);
          }
        }}
      >
        <DialogContent className="flex max-h-[92vh] w-[min(96vw,1100px)] flex-col sm:max-w-5xl">
          <DialogHeader>
            <DialogTitle>
              {t.editorTitle}
              {editor ? ` · ${editor.entry.name}` : ""}
            </DialogTitle>
            <DialogDescription>{t.editorHint}</DialogDescription>
          </DialogHeader>
          {editorLoading ? (
            <Skeleton className="h-[55vh] w-full" />
          ) : (
            editor && (
              <>
                <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                  <span className="truncate font-mono">
                    {editor.entry.path}
                  </span>
                  <Badge variant="outline">
                    {formatSize(
                      new TextEncoder().encode(editor.content).length,
                    )}{" "}
                    · {editor.entry.name.split(".").pop()?.toUpperCase()}
                  </Badge>
                </div>
                <div className="flex min-w-0 items-center gap-1 overflow-x-auto border-b pb-1">
                  {editorTabs.map((tab) => (
                    <div
                      key={tab.entry.path}
                      className={`flex shrink-0 items-center gap-1 rounded-t-md border px-2 py-1.5 text-xs ${editor.entry.path === tab.entry.path ? "bg-muted" : "bg-background"}`}
                    >
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => setEditor(tab)}
                        className="h-7 max-w-36 truncate px-1.5"
                      >
                        {tab.entry.name}
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-xs"
                        aria-label={`${t.close} ${tab.entry.name}`}
                        onClick={() => closeEditorTab(tab.entry.path)}
                      >
                        <X className="size-3" />
                      </Button>
                    </div>
                  ))}
                </div>
                <MonacoFileEditor
                  filename={editor.entry.name}
                  value={editor.content}
                  onChange={(value) => {
                    const updated = { ...editor, content: value };
                    setEditor(updated);
                    setEditorTabs((current) =>
                      current.map((tab) =>
                        tab.entry.path === updated.entry.path ? updated : tab,
                      ),
                    );
                  }}
                  locale={locale}
                  theme={resolvedTheme === "dark" ? "dark" : "light"}
                />
              </>
            )
          )}
          <DialogFooter className="flex-row justify-between">
            <Button
              type="button"
              variant="outline"
              disabled={!editor || editorSaving}
              onClick={() => editor && void openEditor(editor.entry)}
            >
              {t.reload}
            </Button>
            <div className="flex gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setEditor(null)}
              >
                {t.cancel}
              </Button>
              <Button
                type="button"
                disabled={!editor || editorSaving}
                onClick={() => void saveEditor()}
              >
                <Save className="size-4" />
                {editorSaving ? t.saving : t.save}
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog
        open={action !== null}
        onOpenChange={(open) => {
          if (!open) setAction(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {action === "mkdir" ? t.newFolder : t.rename}
            </DialogTitle>
            <DialogDescription>
              {action === "mkdir" ? t.folderName : t.newName}
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(event) => void submitAction(event)}
            className="space-y-4"
          >
            <Input
              autoFocus
              value={name}
              onChange={(event) => setName(event.target.value)}
              maxLength={255}
              required
              aria-label={action === "mkdir" ? t.folderName : t.newName}
            />
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setAction(null)}
              >
                {t.cancel}
              </Button>
              <Button type="submit" disabled={busy || !name.trim()}>
                {busy ? t.save : action === "mkdir" ? t.create : t.save}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmActionDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
        title={t.deleteConfirm}
        description={(deleteTarget?.name ?? "") + " — " + t.deleteDesc}
        cancelLabel={t.cancel}
        confirmLabel={t.remove}
        onConfirm={() => void deleteFile()}
        busy={busy}
      />
    </Card>
  );
}
