"use client";

import { useCallback, useMemo, useState } from "react";
import { File, Folder, Home, RefreshCw, Server } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

type Host = { id:string; name:string; hostname:string; username:string };
type Entry = { name:string; path:string; is_dir:boolean; size:number; modified_at:string };
type Locale = "ar" | "en";

const labels = {
 en:{title:"Remote files",description:"Browse files and folders over a verified SSH connection.",host:"SSH host",choose:"Select a host",path:"Remote path",refresh:"Refresh",name:"Name",size:"Size",modified:"Modified",directory:"Folder",file:"File",empty:"This directory is empty.",selectHost:"Choose a saved host to browse its files.",loading:"Loading directory…",error:"Could not load remote files",trust:"SSH host key verification is required before connecting."},
 ar:{title:"الملفات البعيدة",description:"تصفح الملفات والمجلدات عبر اتصال SSH موثّق.",host:"خادم SSH",choose:"اختر خادماً",path:"المسار البعيد",refresh:"تحديث",name:"الاسم",size:"الحجم",modified:"آخر تعديل",directory:"مجلد",file:"ملف",empty:"هذا المجلد فارغ.",selectHost:"اختر خادماً محفوظاً لتصفح ملفاته.",loading:"جارٍ تحميل المجلد…",error:"تعذر تحميل الملفات البعيدة",trust:"يجب التحقق من مفتاح مضيف SSH قبل الاتصال."}
};

function formatSize(bytes:number) {
 if (bytes < 1024) return `${bytes} B`;
 const units = ["KB","MB","GB","TB"];
 let value = bytes / 1024; let index = 0;
 while (value >= 1024 && index < units.length - 1) { value /= 1024; index++; }
 return `${value.toFixed(1)} ${units[index]}`;
}

export function FileBrowser({ hosts, locale }: { hosts:Host[]; locale:Locale }) {
 const t = labels[locale];
 const [hostID,setHostID] = useState("");
 const [remotePath,setRemotePath] = useState(".");
 const [entries,setEntries] = useState<Entry[]>([]);
 const [loading,setLoading] = useState(false);
 const [error,setError] = useState("");
 const selectedHost = hosts.find((host)=>host.id===hostID);
 const parts = useMemo(()=>remotePath === "." ? [] : remotePath.split("/").filter(Boolean),[remotePath]);
 const load = useCallback(async (id:string,path:string) => {
  if (!id) return;
  setLoading(true); setError("");
  try {
   const response = await fetch(`/api/v1/hosts/${encodeURIComponent(id)}/files?path=${encodeURIComponent(path)}`,{cache:"no-store"});
   const result = await response.json();
   if (!response.ok) throw new Error(result.error ?? t.error);
   setRemotePath(result.path); setEntries(result.entries ?? []);
  } catch (reason) {
   const message = reason instanceof Error ? reason.message : t.error;
   setError(message); setEntries([]); toast.error(t.error,{description:message});
  } finally { setLoading(false); }
 },[t.error]);
 function goTo(next:string) { setRemotePath(next); void load(hostID,next); }
 function parentPath() {
  if (!parts.length) return;
  const next = parts.slice(0,-1).join("/") || (remotePath.startsWith("/") ? "/" : ".");
  goTo(next);
 }
 return <Card>
  <CardHeader className="gap-4 sm:flex-row sm:items-center sm:justify-between">
   <div className="space-y-1"><CardTitle>{t.title}</CardTitle><CardDescription>{t.description}</CardDescription></div>
   <div className="flex flex-wrap items-center gap-2">
    <div className="w-full min-w-48 sm:w-64">
     <Select value={hostID} onValueChange={(value)=>{const next=value??"";setHostID(next);setRemotePath(".");setEntries([]);setError("");if(next) void load(next,".");}}>
      <SelectTrigger aria-label={t.host}><SelectValue placeholder={t.choose}/></SelectTrigger>
      <SelectContent>{hosts.map((host)=><SelectItem key={host.id} value={host.id}>{host.name} · {host.hostname}</SelectItem>)}</SelectContent>
     </Select>
    </div>
    <Button variant="outline" size="icon" aria-label={t.refresh} disabled={!hostID||loading} onClick={()=>void load(hostID,remotePath)}><RefreshCw className={`size-4 ${loading?"animate-spin":""}`}/></Button>
   </div>
  </CardHeader>
  <CardContent className="space-y-4">
   {!hostID ? <div className="flex min-h-64 flex-col items-center justify-center gap-3 rounded-lg border border-dashed text-center"><Server className="size-8 text-muted-foreground"/><p className="text-sm text-muted-foreground">{hosts.length ? t.selectHost : (locale==="ar"?"أضف خادم SSH أولاً.":"Add an SSH host first.")}</p></div> : <>
    <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-muted/30 px-3 py-2 text-sm">
     <Button variant="ghost" size="sm" className="h-7 px-2" onClick={()=>goTo(remotePath.startsWith("/")?"/":".")}><Home className="size-3.5"/></Button>
     {parts.map((part,index)=><span key={`${index}-${part}`} className="flex items-center gap-1 text-muted-foreground"><span>/</span><Button variant="ghost" size="sm" className="h-7 px-1.5 text-foreground" onClick={()=>goTo(`${remotePath.startsWith("/")?"/":""}${parts.slice(0,index+1).join("/")}`)}>{part}</Button></span>)}
     <Badge variant="outline" className="ms-auto max-w-full truncate font-mono">{remotePath}</Badge>
    </div>
    {loading ? <div className="space-y-2">{[1,2,3,4].map(n=><Skeleton key={n} className="h-11 w-full"/>)}</div> : error ? <div className="rounded-lg border border-destructive/30 bg-destructive/5 p-4 text-sm text-destructive">{error}<p className="mt-2 text-xs">{t.trust}</p></div> : <Table>
     <TableHeader><TableRow><TableHead>{t.name}</TableHead><TableHead className="w-28">{t.size}</TableHead><TableHead className="hidden sm:table-cell">{t.modified}</TableHead><TableHead className="w-24">{locale==="ar"?"النوع":"Type"}</TableHead></TableRow></TableHeader>
     <TableBody>
      {parts.length>0 && <TableRow className="cursor-pointer" onClick={parentPath}><TableCell className="font-medium">..</TableCell><TableCell>—</TableCell><TableCell className="hidden sm:table-cell">—</TableCell><TableCell>—</TableCell></TableRow>}
      {entries.map(entry=><TableRow key={entry.path} className={entry.is_dir?"cursor-pointer":""} onClick={()=>entry.is_dir&&goTo(entry.path)}>
       <TableCell><span className="flex items-center gap-2"><span className="grid size-7 place-items-center rounded-md bg-muted">{entry.is_dir?<Folder className="size-4 text-primary"/>:<File className="size-4 text-muted-foreground"/>}</span><span className="truncate font-medium">{entry.name}</span></span></TableCell>
       <TableCell className="text-xs tabular-nums text-muted-foreground">{entry.is_dir?"—":formatSize(entry.size)}</TableCell>
       <TableCell className="hidden sm:table-cell text-xs text-muted-foreground">{new Date(entry.modified_at).toLocaleString(locale==="ar"?"ar-YE":"en-US")}</TableCell>
       <TableCell><Badge variant="secondary">{entry.is_dir?t.directory:t.file}</Badge></TableCell>
      </TableRow>)}
      {!entries.length && !parts.length && <TableRow><TableCell colSpan={4} className="h-28 text-center text-muted-foreground">{t.empty}</TableCell></TableRow>}
     </TableBody>
    </Table>}
    {selectedHost && <p className="text-xs text-muted-foreground">{selectedHost.username}@{selectedHost.hostname} · SFTP</p>}
   </>}
  </CardContent>
 </Card>;
}
