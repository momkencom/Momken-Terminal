import type { ReactNode } from "react";
import type { LucideIcon } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

type WorkspacePageHeaderProps = {
  eyebrow: string;
  title: string;
  description: string;
  statusLabel: string;
  status: "online" | "offline";
  actions?: ReactNode;
};

export function WorkspacePageHeader({
  eyebrow,
  title,
  description,
  statusLabel,
  status,
  actions,
}: WorkspacePageHeaderProps) {
  return (
    <section className="flex flex-col justify-between gap-4 rounded-lg border border-border/80 bg-card px-4 py-4 shadow-sm shadow-black/[0.03] sm:px-5 lg:flex-row lg:items-center lg:px-6">
      <div className="min-w-0 space-y-2">
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span
            aria-hidden="true"
            className={`size-2 rounded-full ${status === "online" ? "bg-emerald-500" : "bg-amber-500"}`}
          />
          <span>{eyebrow}</span>
          <Badge variant={status === "online" ? "secondary" : "outline"} className="font-normal">
            {statusLabel}
          </Badge>
        </div>
        <h1 className="text-xl font-semibold tracking-tight sm:text-2xl">{title}</h1>
        <p className="max-w-3xl text-sm leading-6 text-muted-foreground">{description}</p>
      </div>
      {actions ? <div className="flex w-full flex-wrap items-center gap-2 lg:w-auto lg:shrink-0">{actions}</div> : null}
    </section>
  );
}

type WorkspaceStatCardProps = {
  label: string;
  value: ReactNode;
  detail: string;
  icon: LucideIcon;
  loading?: boolean;
};

export function WorkspaceStatCard({
  label,
  value,
  detail,
  icon: Icon,
  loading = false,
}: WorkspaceStatCardProps) {
  return (
    <Card className="gap-3 py-4 shadow-none">
      <CardHeader className="flex-row items-center justify-between gap-2 px-4">
        <CardDescription>{label}</CardDescription>
        <span className="grid size-8 place-items-center rounded-lg border bg-muted/60 text-muted-foreground">
          <Icon aria-hidden="true" className="size-4" />
        </span>
      </CardHeader>
      <CardContent className="px-4">
        <div className="min-h-8 text-2xl font-semibold tracking-tight tabular-nums">
          {loading ? <Skeleton className="h-7 w-14" /> : value}
        </div>
        <p className="mt-1 text-xs leading-5 text-muted-foreground">{detail}</p>
      </CardContent>
    </Card>
  );
}
