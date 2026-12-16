"use client";

import { type FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import { TerminalSquare, UserPlus } from "lucide-react";
import { toast } from "sonner";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { getPostLoginDestination } from "@/lib/post-login-navigation";

type RegistrationInfo = {
  mode: "open" | "invite_only" | "closed";
  enabled: boolean;
  invite_required: boolean;
};

export default function RegisterPage() {
  const [info, setInfo] = useState<RegistrationInfo | null>(null);
  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [inviteCode, setInviteCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    fetch("/api/v1/auth/registration", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("تعذر التحقق من حالة التسجيل");
        return (await response.json()) as RegistrationInfo;
      })
      .then((result) => {
        if (active) setInfo(result);
      })
      .catch(() => {
        if (active) setInfo({ mode: "closed", enabled: false, invite_required: false });
      });
    return () => {
      active = false;
    };
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/v1/auth/register", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          email,
          display_name: displayName,
          password,
          invite_code: inviteCode,
        }),
      });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "تعذر إنشاء الحساب");
      toast.success("تم إنشاء الحساب بنجاح");
      window.location.replace(getPostLoginDestination(window.location.search));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "تعذر إنشاء الحساب");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main dir="rtl" className="grid min-h-svh place-items-center bg-muted/30 p-4">
      <Card className="w-full max-w-md gap-0 overflow-hidden shadow-lg shadow-foreground/5">
        <CardHeader className="items-center gap-3 border-b px-6 py-8 text-center sm:px-8">
          <div className="grid size-14 place-items-center rounded-2xl bg-primary text-primary-foreground">
            <TerminalSquare className="size-7" />
          </div>
          <CardTitle className="text-2xl">إنشاء حساب Momken Terminal</CardTitle>
          <CardDescription>
            حساب شخصي مستقل لإدارة أجهزتك واتصالاتك.
          </CardDescription>
        </CardHeader>
        <CardContent className="px-6 py-6 sm:px-8">
          {info === null ? (
            <div className="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
              <Spinner /> جارٍ التحقق من إمكانية التسجيل…
            </div>
          ) : !info.enabled ? (
            <Alert>
              <AlertTitle>التسجيل غير متاح حاليًا</AlertTitle>
              <AlertDescription>
                {info.mode === "invite_only"
                  ? "التسجيل بالدعوات غير مهيأ حاليًا. تواصل مع مسؤول الخدمة."
                  : "تم إيقاف إنشاء الحسابات الجديدة حاليًا."}
              </AlertDescription>
            </Alert>
          ) : (
            <form onSubmit={submit} className="space-y-4">
              <Field>
                <FieldLabel htmlFor="register-name">الاسم</FieldLabel>
                <Input
                  id="register-name"
                  autoComplete="name"
                  value={displayName}
                  onChange={(event) => setDisplayName(event.target.value)}
                  placeholder="اسمك"
                  maxLength={80}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="register-email">البريد الإلكتروني</FieldLabel>
                <Input
                  id="register-email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  placeholder="name@example.com"
                  required
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="register-password">كلمة المرور</FieldLabel>
                <Input
                  id="register-password"
                  type="password"
                  autoComplete="new-password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  minLength={12}
                  maxLength={72}
                  required
                />
                <FieldDescription>12 حرفًا على الأقل.</FieldDescription>
              </Field>
              {info.invite_required && (
                <Field>
                  <FieldLabel htmlFor="register-invite">رمز الدعوة</FieldLabel>
                  <Input
                    id="register-invite"
                    autoComplete="one-time-code"
                    value={inviteCode}
                    onChange={(event) => setInviteCode(event.target.value)}
                    required
                  />
                </Field>
              )}
              {error && (
                <Alert variant="destructive">
                  <AlertTitle>تعذر إنشاء الحساب</AlertTitle>
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
              )}
              <Button type="submit" className="w-full" disabled={busy}>
                {busy ? <Spinner data-icon="inline-start" /> : <UserPlus data-icon="inline-start" />}
                {busy ? "جارٍ إنشاء الحساب…" : "إنشاء الحساب"}
              </Button>
            </form>
          )}
        </CardContent>
        <CardFooter className="justify-center border-t bg-muted/20 px-6 py-4 sm:px-8">
          <Link href="/login" className="text-sm text-primary underline-offset-4 hover:underline">
            لديك حساب بالفعل؟ تسجيل الدخول
          </Link>
        </CardFooter>
      </Card>
    </main>
  );
}
