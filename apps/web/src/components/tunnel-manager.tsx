"use client";

import { useCallback, useEffect, useState } from "react";
import { ArrowDownUp, CircleStop, Loader2, Plus, RefreshCw, ShieldAlert } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

type Tunnel = { id: string; type: "local" | "remote" | "dynamic"; listen_host: string; listen_port: number; target_host?: string; target_port?: number; allow_public_bind?: boolean; state: string; address: string; started_at: string };
type Props = { sessionId: string; locale: "ar" | "en" };

export function TunnelManager({ sessionId, locale }: Props) {
 const ar=locale==="ar";
 const [items,setItems]=useState<Tunnel[]>([]);
 const [type,setType]=useState<Tunnel["type"]>("local");
 const [listenHost,setListenHost]=useState("127.0.0.1");
 const [listenPort,setListenPort]=useState("8080");
 const [targetHost,setTargetHost]=useState("127.0.0.1");
 const [targetPort,setTargetPort]=useState("80");
 const [allowPublic,setAllowPublic]=useState(false);
 const [busy,setBusy]=useState(false);
 const base="/api/v1/terminal/sessions/"+sessionId+"/tunnels";
 const refresh=useCallback(async()=>{ if(!sessionId)return; try { const r=await fetch(base,{cache:"no-store"}); const p=await r.json(); if(!r.ok) throw new Error(p.error); setItems(Array.isArray(p.tunnels)?p.tunnels:[]); } catch(e) { toast.error(e instanceof Error?e.message:"Could not load tunnels"); } },[base,sessionId]);
 useEffect(()=>{ let alive=true; fetch(base,{cache:"no-store"}).then(async r=>{const p=await r.json();if(!r.ok)throw new Error(p.error);return p;}).then(p=>{if(alive)setItems(Array.isArray(p.tunnels)?p.tunnels:[]);}).catch(e=>{if(alive)toast.error(e instanceof Error?e.message:"Could not load tunnels");}); return ()=>{alive=false;}; },[base]);
 async function create(){ setBusy(true); try { const payload={type,listen_host:listenHost,listen_port:Number(listenPort),...(type!=="dynamic"?{target_host:targetHost,target_port:Number(targetPort)}:{}),allow_public_bind:allowPublic}; const r=await fetch(base,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(payload)}); const p=await r.json(); if(!r.ok)throw new Error(p.error??"Could not create tunnel"); toast.success(ar?"تم تشغيل النفق":"Tunnel started"); await refresh(); } catch(e){toast.error(e instanceof Error?e.message:"Could not create tunnel");} finally{setBusy(false);} }
 async function stop(id:string){try{const r=await fetch(base+"/"+id,{method:"DELETE"});if(!r.ok){const p=await r.json().catch(()=>({}));throw new Error(p.error??"Could not stop tunnel");}await refresh();}catch(e){toast.error(e instanceof Error?e.message:"Could not stop tunnel");}}
 const field="h-9 min-w-0 w-full rounded-md border bg-background px-3 text-sm";
 return <Card>
  <CardHeader className="gap-1 pb-3"><div className="flex items-center justify-between"><CardTitle className="flex items-center gap-2 text-base"><ArrowDownUp className="size-4 text-primary"/>{ar?"أنفاق SSH":"SSH tunnels"}</CardTitle><Badge variant="outline">{items.length}/16</Badge></div><CardDescription>{ar?"تمرير المنافذ عبر جلسة SSH الحالية؛ تعمل منافذ الاستماع على خادم API":"Forward TCP traffic through this verified SSH session; listeners run on the API server"}</CardDescription></CardHeader>
  <CardContent className="space-y-3">
   <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
    <label className="col-span-2 space-y-1 text-xs sm:col-span-1"><span>{ar?"النوع":"Type"}</span><select className={field} value={type} onChange={e=>{const next=e.target.value as Tunnel["type"];setType(next);setListenPort(next==="dynamic"?"1080":next==="remote"?"9000":"8080");setListenHost("127.0.0.1");}}><option value="local">Local</option><option value="remote">Remote</option><option value="dynamic">SOCKS5</option></select></label>
    <label className="space-y-1 text-xs"><span>{ar?"عنوان الاستماع":"Listen address"}</span><input className={field} value={listenHost} onChange={e=>setListenHost(e.target.value)} /></label>
    <label className="space-y-1 text-xs"><span>{ar?"منفذ الاستماع":"Listen port"}</span><input className={field} type="number" min="1" max="65535" value={listenPort} onChange={e=>setListenPort(e.target.value)} /></label>
    {type!=="dynamic"&&<><label className="space-y-1 text-xs"><span>{ar?"الخادم الهدف":"Target host"}</span><input className={field} value={targetHost} onChange={e=>setTargetHost(e.target.value)} /></label><label className="space-y-1 text-xs"><span>{ar?"منفذ الهدف":"Target port"}</span><input className={field} type="number" min="1" max="65535" value={targetPort} onChange={e=>setTargetPort(e.target.value)} /></label></>}
   </div>
   {type==="remote"&&<label className="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/5 p-2 text-xs"><input type="checkbox" checked={allowPublic} onChange={e=>setAllowPublic(e.target.checked)} className="mt-0.5"/><span className="flex items-center gap-1"><ShieldAlert className="size-3.5 shrink-0 text-amber-600"/>{ar?"أوافق على كشف منفذ النفق خارج واجهة loopback. لا تفعّل ذلك إلا عند الحاجة.":"I explicitly approve exposing this remote listener beyond loopback. Enable only when required."}</span></label>}
   <div className="flex flex-wrap items-center gap-2"><Button size="sm" onClick={()=>void create()} disabled={busy||!sessionId||items.length>=16}><Plus data-icon="inline-start"/>{ar?"إنشاء نفق":"Create tunnel"}</Button><Button size="sm" variant="outline" onClick={()=>void refresh()}><RefreshCw data-icon="inline-start"/>{ar?"تحديث":"Refresh"}</Button><span className="text-[11px] text-muted-foreground">{type==="dynamic"?(ar?"استخدم SOCKS5 على عنوان loopback لخادم API؛ يتم الوصول للوجهات عبر خادم SSH":"Use the API server loopback SOCKS5 address; destinations are reached through the SSH server"):type==="remote"?(ar?"يتم الوصول إلى عنوان الهدف من خادم API؛ ويستمع المنفذ على خادم SSH":"The API server connects to the target; the listener is created on the SSH server"):(ar?"يتم الوصول إلى عنوان الهدف من خادم SSH؛ ويستمع المنفذ على خادم API":"The SSH server connects to the target; the listener runs on the API server")}</span></div>
   {items.length>0&&<div className="divide-y rounded-lg border">{items.map(item=><div key={item.id} className="flex flex-wrap items-center justify-between gap-2 p-3 text-xs"><div className="min-w-0"><div className="flex items-center gap-2"><Badge variant="secondary">{item.type.toUpperCase()}</Badge><Badge variant="outline" className="text-emerald-600">{item.state}</Badge></div><p className="mt-1 font-mono">{item.address}{item.type!=="dynamic"?` → ${item.target_host}:${item.target_port}`:" · SOCKS5"}</p><p className="text-muted-foreground">{item.id}</p></div><Button size="sm" variant="destructive" onClick={()=>void stop(item.id)}><CircleStop data-icon="inline-start"/>{ar?"إيقاف":"Stop"}</Button></div>)}</div>}
   {busy&&<Loader2 className="size-4 animate-spin text-muted-foreground"/>}
  </CardContent>
 </Card>;
}
