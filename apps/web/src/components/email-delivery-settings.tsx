"use client";

import { useCallback, useEffect, useState } from "react";
import { CheckCircle2, LoaderCircle, Mail, RefreshCw, Send, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

type Locale = "ar" | "en";
type EmailSettings = { configured: boolean; host?: string; port?: number; from?: string; tls?: string };
type RegistrationInfo = { mode: "open" | "invite_only" | "closed"; enabled: boolean; invite_required: boolean };

const copy = {
  en: {
    title: "Email delivery (SMTP)", description: "Email transport is configured by the server environment. Secrets are never shown in this workspace.",
    configured: "Configured", missing: "Not configured", host: "SMTP host", port: "Port", sender: "Sender", tls: "Transport security",
    starttls: "STARTTLS required", test: "Send test email to my account", sending: "Sending test email…", sent: "Test email sent",
    loadError: "Could not read email settings", testError: "Could not send the test email", refresh: "Refresh",
    envHint: "Set SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD and SMTP_FROM in the API service environment, then restart the API.",
    registration: "Account registration", open: "Open registration", invite: "Invitation only", closed: "Closed",
    registrationHint: "Controlled by REGISTRATION_MODE (open, invite_only or closed) in the API environment.",
    loading: "Loading settings…", unavailable: "Settings unavailable",
  },
  ar: {
    title: "إرسال البريد الإلكتروني (SMTP)", description: "تُضبط خدمة البريد من متغيرات بيئة الخادم. لا تُعرض كلمات المرور أو أسرار SMTP داخل مساحة العمل.",
    configured: "مُهيأ", missing: "غير مُهيأ", host: "خادم SMTP", port: "المنفذ", sender: "عنوان الإرسال", tls: "حماية الاتصال",
    starttls: "STARTTLS إلزامي", test: "إرسال رسالة اختبار إلى بريدي", sending: "جارٍ إرسال رسالة الاختبار…", sent: "تم إرسال رسالة الاختبار",
    loadError: "تعذر قراءة إعدادات البريد", testError: "تعذر إرسال رسالة الاختبار", refresh: "تحديث",
    envHint: "اضبط SMTP_HOST وSMTP_PORT وSMTP_USERNAME وSMTP_PASSWORD وSMTP_FROM في بيئة خدمة API، ثم أعد تشغيلها.",
    registration: "تسجيل الحسابات", open: "التسجيل مفتوح", invite: "بالدعوات فقط", closed: "مغلق",
    registrationHint: "يُتحكم به عبر REGISTRATION_MODE بقيمة open أو invite_only أو closed في بيئة API.",
    loading: "جارٍ تحميل الإعدادات…", unavailable: "الإعدادات غير متاحة",
  },
} satisfies Record<Locale, Record<string, string>>;

export function EmailDeliverySettings({ locale }: { locale: Locale }) {
  const t = copy[locale];
  const [settings, setSettings] = useState<EmailSettings | null>(null);
  const [registration, setRegistration] = useState<RegistrationInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setFailed(false);
    try {
      const [emailResponse, registrationResponse] = await Promise.all([
        fetch("/api/v1/settings/email", { cache: "no-store" }),
        fetch("/api/v1/auth/registration", { cache: "no-store" }),
      ]);
      if (!emailResponse.ok || !registrationResponse.ok) throw new Error(t.loadError);
      const [email, mode] = await Promise.all([emailResponse.json(), registrationResponse.json()]);
      setSettings(email as EmailSettings);
      setRegistration(mode as RegistrationInfo);
    } catch {
      setFailed(true);
      toast.error(t.loadError);
    } finally {
      setLoading(false);
    }
  }, [t.loadError]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load]);

  async function sendTest() {
    setSending(true);
    try {
      const response = await fetch("/api/v1/settings/email/test", { method: "POST" });
      const result = await response.json().catch(() => ({})) as { error?: string };
      if (!response.ok) throw new Error(result.error || t.testError);
      toast.success(t.sent);
    } catch (error) {
      toast.error(t.testError, { description: error instanceof Error ? error.message : undefined });
    } finally {
      setSending(false);
    }
  }

  const registrationLabel = registration?.mode === "open" ? t.open : registration?.mode === "invite_only" ? t.invite : t.closed;

  return (
    <div className="space-y-4" dir={locale === "ar" ? "rtl" : "ltr"}>
      <Card>
        <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3 space-y-0">
          <div className="space-y-1.5">
            <div className="flex items-center gap-2"><Mail className="size-5 text-primary" /><CardTitle>{t.title}</CardTitle></div>
            <CardDescription className="max-w-2xl leading-6">{t.description}</CardDescription>
          </div>
          <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading} className="gap-2">
            {loading ? <LoaderCircle className="size-4 animate-spin" /> : <RefreshCw className="size-4" />}{t.refresh}
          </Button>
        </CardHeader>
        <CardContent className="space-y-4">
          {loading ? <div className="flex min-h-24 items-center justify-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-4 animate-spin" />{t.loading}</div> : failed || !settings ? <p className="py-6 text-center text-sm text-muted-foreground">{t.unavailable}</p> : (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant={settings.configured ? "default" : "secondary"} className="gap-1"><span className={settings.configured ? "size-1.5 rounded-full bg-current" : "size-1.5 rounded-full bg-muted-foreground"} />{settings.configured ? t.configured : t.missing}</Badge>
                {settings.configured && <span className="text-xs text-muted-foreground">{settings.host}:{settings.port}</span>}
              </div>
              {settings.configured && (
                <dl className="grid gap-3 rounded-xl border p-4 text-sm sm:grid-cols-3">
                  <div><dt className="text-xs text-muted-foreground">{t.host}</dt><dd className="mt-1 break-all font-medium">{settings.host}</dd></div>
                  <div><dt className="text-xs text-muted-foreground">{t.port}</dt><dd className="mt-1 font-medium">{settings.port}</dd></div>
                  <div><dt className="text-xs text-muted-foreground">{t.sender}</dt><dd className="mt-1 break-all font-medium">{settings.from}</dd></div>
                  <div className="sm:col-span-3 flex items-center gap-2 text-xs text-muted-foreground"><ShieldCheck className="size-4 text-emerald-600" />{t.starttls}</div>
                </dl>
              )}
              <p className="text-xs leading-6 text-muted-foreground">{t.envHint}</p>
              <Button onClick={() => void sendTest()} disabled={!settings.configured || sending} className="gap-2">
                {sending ? <LoaderCircle className="size-4 animate-spin" /> : <Send className="size-4" />}{sending ? t.sending : t.test}
              </Button>
            </>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader className="space-y-1.5">
          <div className="flex items-center gap-2"><CheckCircle2 className="size-5 text-primary" /><CardTitle>{t.registration}</CardTitle></div>
          <CardDescription>{t.registrationHint}</CardDescription>
        </CardHeader>
        <CardContent>
          {loading ? <span className="text-sm text-muted-foreground">{t.loading}</span> : registration ? <Badge variant={registration.mode === "open" ? "default" : "secondary"}>{registrationLabel}</Badge> : <span className="text-sm text-muted-foreground">{t.unavailable}</span>}
        </CardContent>
      </Card>
    </div>
  );
}
