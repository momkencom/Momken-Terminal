"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

type Point = {
  collected_at: string;
  metrics: {
    memory_total_bytes: number;
    memory_available_bytes: number;
    disk_total_bytes: number;
    disk_used_bytes: number;
    load_1m: number;
  };
};

type Props = { points: Point[]; locale: "ar" | "en"; hours: number };

type SeriesPoint = { time: string; value: number };

function SeriesChart({ points, color, suffix = "%", emptyLabel }: { points: SeriesPoint[]; color: string; suffix?: string; emptyLabel: string }) {
  if (points.length === 0) return <div className="flex h-40 items-center justify-center text-sm text-muted-foreground">{emptyLabel}</div>;
  return <div className="h-40 w-full text-xs"><ResponsiveContainer width="100%" height="100%"><AreaChart data={points} margin={{ top: 8, right: 8, bottom: 0, left: -18 }}><defs><linearGradient id={`monitor-${color.replace(/[^a-z0-9]/gi, "")}`} x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={color} stopOpacity={0.24}/><stop offset="100%" stopColor={color} stopOpacity={0.015}/></linearGradient></defs><CartesianGrid vertical={false} stroke="var(--border)" strokeDasharray="3 4"/><XAxis dataKey="time" tickLine={false} axisLine={false} minTickGap={28} tick={{ fill: "var(--muted-foreground)", fontSize: 10 }}/><YAxis tickLine={false} axisLine={false} tick={{ fill: "var(--muted-foreground)", fontSize: 10 }} width={36}/><Tooltip contentStyle={{ background: "var(--popover)", border: "1px solid var(--border)", borderRadius: 10, color: "var(--popover-foreground)", fontSize: 12 }} formatter={(value) => [`${Number(value).toFixed(1)}${suffix}`, ""]}/><Area type="monotone" dataKey="value" stroke={color} strokeWidth={2} fill={`url(#monitor-${color.replace(/[^a-z0-9]/gi, "")})`} activeDot={{ r: 3, strokeWidth: 0 }} dot={false}/></AreaChart></ResponsiveContainer></div>;
}

export function MonitoringHistoryCharts({ points, locale, hours }: Props) {
  const ar = locale === "ar";
  const toSeries = (selector: (point: Point) => number): SeriesPoint[] => points.map((point) => ({ time: new Date(point.collected_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }), value: Number(selector(point).toFixed(2)) }));
  const memory = toSeries((point) => point.metrics.memory_total_bytes > 0 ? (point.metrics.memory_total_bytes - point.metrics.memory_available_bytes) / point.metrics.memory_total_bytes * 100 : 0);
  const disk = toSeries((point) => point.metrics.disk_total_bytes > 0 ? point.metrics.disk_used_bytes / point.metrics.disk_total_bytes * 100 : 0);
  const load = toSeries((point) => point.metrics.load_1m);
  const emptyLabel = ar ? "لا توجد عينات تاريخية بعد" : "No historical samples yet";
  return <section className="space-y-3">
    <div className="flex flex-wrap items-end justify-between gap-2"><div><h3 className="text-base font-semibold">{ar ? "السجل التاريخي للموارد" : "Resource history"}</h3><p className="text-xs text-muted-foreground">{ar ? `بيانات PostgreSQL لآخر ${hours} ساعة` : `PostgreSQL samples from the last ${hours} hours`}</p></div><span className="text-xs text-muted-foreground">{points.length} {ar ? "عينة" : "samples"}</span></div>
    <div className="grid gap-3 lg:grid-cols-3">
      <Card className="gap-2 py-3 shadow-none"><CardHeader className="px-4 pb-0"><CardTitle className="text-sm">{ar ? "استخدام الذاكرة" : "Memory utilization"}</CardTitle><CardDescription>{ar ? "النسبة المئوية من الذاكرة" : "Percentage of total memory"}</CardDescription></CardHeader><CardContent className="px-4"><SeriesChart points={memory} color="var(--chart-1)" emptyLabel={emptyLabel}/></CardContent></Card>
      <Card className="gap-2 py-3 shadow-none"><CardHeader className="px-4 pb-0"><CardTitle className="text-sm">{ar ? "استخدام القرص" : "Disk utilization"}</CardTitle><CardDescription>{ar ? "المساحة المستخدمة من الجذر /" : "Used space on root filesystem"}</CardDescription></CardHeader><CardContent className="px-4"><SeriesChart points={disk} color="var(--chart-2)" emptyLabel={emptyLabel}/></CardContent></Card>
      <Card className="gap-2 py-3 shadow-none"><CardHeader className="px-4 pb-0"><CardTitle className="text-sm">{ar ? "متوسط حمل المعالج" : "CPU load average"}</CardTitle><CardDescription>{ar ? "متوسط الحمل خلال دقيقة" : "One-minute load average"}</CardDescription></CardHeader><CardContent className="px-4"><SeriesChart points={load} color="var(--chart-3)" suffix="" emptyLabel={emptyLabel}/></CardContent></Card>
    </div>
  </section>;
}
