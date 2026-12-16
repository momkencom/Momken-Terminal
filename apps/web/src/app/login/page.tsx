"use client";

import { type FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import { Eye, EyeOff, ShieldCheck, TerminalSquare } from "lucide-react";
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
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Spinner } from "@/components/ui/spinner";
import { getPostLoginDestination } from "@/lib/post-login-navigation";

export default function LoginPage() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [registrationEnabled, setRegistrationEnabled] = useState(false);
  const demoLoginEnabled = process.env.NEXT_PUBLIC_DEMO_LOGIN_ENABLED === "true";

  useEffect(() => {
    let active = true;
    fetch("/api/v1/auth/registration", { cache: "no-store" })
      .then((response) => (response.ok ? response.json() : null))
      .then((result) => {
        if (active && result?.enabled === true) setRegistrationEnabled(true);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/v1/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "تعذر تسجيل الدخول");
      const destination = getPostLoginDestination(window.location.search);
      toast.success("تم تسجيل الدخول بنجاح");
      // OAuth authorization is served through a Next.js rewrite to the API.
      // A full navigation ensures the browser follows the API redirect instead
      // of treating it as a client-side App Router transition.
      window.location.replace(destination);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "تعذر تسجيل الدخول");
    } finally {
      setBusy(false);
    }
  }

  async function demoLogin() {
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/demo-login", { method: "POST" });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "تعذر تسجيل دخول الديمو");
      toast.success("تم تسجيل الدخول بحساب الديمو");
      window.location.replace(getPostLoginDestination(window.location.search));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "تعذر تسجيل دخول الديمو");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main
      dir="rtl"
      className="relative grid min-h-svh place-items-center overflow-hidden bg-muted/30 p-4"
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_top,var(--color-primary)/8%,transparent_55%)]"
      />
      <Card className="relative w-full max-w-md gap-0 overflow-hidden shadow-lg shadow-foreground/5">
        <CardHeader className="items-center gap-4 border-b px-6 py-8 text-center sm:px-8">
          <div className="grid size-14 place-items-center rounded-2xl bg-primary text-primary-foreground shadow-sm">
            <TerminalSquare className="size-7" />
          </div>
          <div className="space-y-1.5">
            <CardTitle className="text-2xl tracking-tight">
              Momken Terminal
            </CardTitle>
            <CardDescription>
              مساحة آمنة لإدارة الأجهزة واتصالات SSH والملفات والطرفيات.
            </CardDescription>
          </div>
          <div className="flex flex-wrap items-center justify-center gap-2">
            <span className="inline-flex items-center gap-1.5 rounded-full border bg-muted/50 px-2.5 py-1 text-xs text-muted-foreground">
              <ShieldCheck className="size-3.5" />
              تشفير وحماية
            </span>
            <span className="rounded-full border bg-muted/50 px-2.5 py-1 text-xs text-muted-foreground">
              OAuth 2.1 · MCP
            </span>
          </div>
        </CardHeader>
        <CardContent className="px-6 py-6 sm:px-8">
          <form onSubmit={submit}>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="login-email">البريد الإلكتروني</FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id="login-email"
                    type="email"
                    autoComplete="username"
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                    placeholder="name@example.com"
                    required
                  />
                </InputGroup>
              </Field>
              <Field>
                <FieldLabel htmlFor="login-password">كلمة المرور</FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id="login-password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                    placeholder="••••••••••••"
                    required
                  />
                  <InputGroupAddon align="inline-end">
                    <InputGroupButton
                      type="button"
                      aria-label={
                        showPassword ? "إخفاء كلمة المرور" : "إظهار كلمة المرور"
                      }
                      onClick={() => setShowPassword((value) => !value)}
                    >
                      {showPassword ? <EyeOff /> : <Eye />}
                    </InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
                <FieldDescription>
                  استخدم البريد وكلمة المرور المرتبطين بحسابك.
                </FieldDescription>
              </Field>
              {error && (
                <Alert variant="destructive">
                  <AlertTitle>تعذر تسجيل الدخول</AlertTitle>
                  <AlertDescription>
                    <FieldError>{error}</FieldError>
                  </AlertDescription>
                </Alert>
              )}
              <Button type="submit" className="mt-2 w-full" disabled={busy}>
                {busy ? (
                  <Spinner data-icon="inline-start" />
                ) : (
                  <ShieldCheck data-icon="inline-start" />
                )}
                {busy ? "جارٍ التحقق…" : "تسجيل الدخول"}
              </Button>
              {demoLoginEnabled && (
                <Button
                  type="button"
                  variant="outline"
                  className="w-full"
                  disabled={busy}
                  onClick={demoLogin}
                >
                  {busy ? <Spinner data-icon="inline-start" /> : <TerminalSquare data-icon="inline-start" />}
                  Demo Login Admin
                </Button>
              )}
            </FieldGroup>
          </form>
        </CardContent>
        <CardFooter className="flex-col justify-center gap-2 border-t bg-muted/20 px-6 py-4 sm:px-8">
          <p className="text-center text-xs text-muted-foreground">
            جلسة آمنة · بيانات اعتماد مشفّرة · وصول محكوم الصلاحيات
          </p>
          {registrationEnabled && (
            <Link href="/register" className="text-sm text-primary underline-offset-4 hover:underline">
              ليس لديك حساب؟ إنشاء حساب جديد
            </Link>
          )}
        </CardFooter>
      </Card>
    </main>
  );
}
