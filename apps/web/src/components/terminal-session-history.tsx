"use client";

import { useCallback, useEffect, useState } from "react";
import { Clock3, Play, RefreshCw } from "lucide-react";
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
  normalizeSessionHistory,
  type TerminalSessionHistoryItem,
} from "@/lib/session-history";

type Locale = "ar" | "en";

export function TerminalSessionHistory({
  locale,
  onReopen,
}: {
  locale: Locale;
  onReopen: (hostId: string, hostName: string) => void;
}) {
  const [items, setItems] = useState<TerminalSessionHistoryItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [expanded, setExpanded] = useState(false);
  const ar = locale === "ar";

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const response = await fetch("/api/v1/terminal/sessions", {
        cache: "no-store",
      });
      if (!response.ok)
        throw new Error(
          ar ? "تعذر تحميل سجل الجلسات" : "Could not load session history",
        );
      const payload = (await response.json()) as { sessions?: unknown };
      setItems(normalizeSessionHistory(payload.sessions));
    } catch (error) {
      toast.error(
        ar ? "تعذر تحميل سجل الجلسات" : "Could not load session history",
        { description: error instanceof Error ? error.message : undefined },
      );
    } finally {
      setLoading(false);
    }
  }, [ar]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void refresh();
    }, 0);
    return () => window.clearTimeout(timer);
  }, [refresh]);

  const stateLabel = (state: string) => {
    const labels: Record<string, [string, string]> = {
      active: ["نشطة", "Active"],
      connecting: ["جارٍ الاتصال", "Connecting"],
      closed: ["مغلقة", "Closed"],
      failed: ["فشلت", "Failed"],
    };
    return labels[state]?.[ar ? 0 : 1] ?? state;
  };

  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-3 space-y-0">
        <div className="min-w-0 space-y-1">
          <CardTitle className="flex items-center gap-2 text-base">
            <Clock3 className="size-4 text-primary" />
            {ar ? "سجل جلسات SSH" : "SSH session history"}
          </CardTitle>
          <CardDescription>
            {ar
              ? "آخر 30 جلسة محفوظة. إعادة الفتح تنشئ اتصالاً جديداً."
              : "Last 30 recorded sessions. Reopen starts a fresh SSH connection."}
          </CardDescription>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Badge variant="outline">{items.length}</Badge>
          <Button
            size="icon"
            variant="ghost"
            onClick={() => void refresh()}
            disabled={loading}
            aria-label={ar ? "تحديث السجل" : "Refresh history"}
          >
            <RefreshCw className={`size-4 ${loading ? "animate-spin" : ""}`} />
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => setExpanded((value) => !value)}
          >
            {expanded ? (ar ? "إخفاء" : "Hide") : ar ? "عرض" : "Show"}
          </Button>
        </div>
      </CardHeader>
      {expanded && (
        <CardContent className="pt-0">
          {loading && !items.length ? (
            <p className="py-5 text-center text-sm text-muted-foreground">
              {ar ? "جارٍ تحميل السجل…" : "Loading history…"}
            </p>
          ) : items.length === 0 ? (
            <p className="py-5 text-center text-sm text-muted-foreground">
              {ar ? "لا توجد جلسات سابقة بعد." : "No previous sessions yet."}
            </p>
          ) : (
            <div className="divide-y">
              {items.map((item) => (
                <div
                  key={item.id}
                  className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center"
                >
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-sm font-medium">
                        {item.host_name}
                      </span>
                      <Badge
                        variant={
                          item.state === "active"
                            ? "secondary"
                            : item.state === "failed"
                              ? "destructive"
                              : "outline"
                        }
                      >
                        {stateLabel(item.state)}
                      </Badge>
                    </div>
                    <p className="text-xs text-muted-foreground" dir="auto">
                      {new Intl.DateTimeFormat(ar ? "ar" : "en", {
                        dateStyle: "medium",
                        timeStyle: "short",
                      }).format(new Date(item.started_at))}
                    </p>
                    <p className="font-mono text-[10px] text-muted-foreground">
                      {item.id.slice(0, 12)}
                    </p>
                  </div>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => onReopen(item.host_id, item.host_name)}
                  >
                    <Play data-icon="inline-start" />
                    {ar ? "فتح جلسة جديدة" : "Open new session"}
                  </Button>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      )}
    </Card>
  );
}
