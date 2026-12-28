"use client";

import { type FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Eye,
  EyeOff,
  Globe2,
  Lock,
  Mail,
  ShieldCheck,
  TerminalSquare,
  User,
} from "lucide-react";
import { toast } from "sonner";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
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
import {
  ADMIN_EMAIL_MAX_LENGTH,
  ADMIN_FULL_NAME_MAX_LENGTH,
  ADMIN_PASSWORD_MAX_BYTES,
  ADMIN_PASSWORD_MIN_BYTES,
  utf8ByteLength,
  validateAdminSetupInput,
} from "@/lib/admin-setup";

type Locale = "en" | "ar";

type SetupStatus = {
  required: boolean;
  completed: boolean;
};

const copy = {
  en: {
    badge: "Initial setup",
    title: "Create first administrator",
    subtitle: "Set up the primary administrator account for Momken Terminal.",
    loading: "Checking setup status…",
    alreadyTitle: "Administrator already configured",
    alreadyDesc:
      "Initial setup has been completed and is now locked. Sign in with your administrator credentials to access the workspace.",
    goToLogin: "Go to sign in",
    fullName: "Full name",
    fullNamePlaceholder: "Alex Rivera",
    email: "Email address",
    emailPlaceholder: "admin@example.com",
    password: "Password",
    passwordPlaceholder: "At least 12 characters",
    confirmPassword: "Confirm password",
    confirmPasswordPlaceholder: "Re-enter your password",
    showPassword: "Show password",
    hidePassword: "Hide password",
    ruleLength: "Between 12 and 72 bytes",
    ruleMatch: "Passwords match",
    submit: "Create administrator account",
    submitting: "Creating account…",
    errorTitle: "Could not complete setup",
    errorCheck: "Could not verify setup status. Please try again.",
    errorGeneric: "Could not create administrator account.",
    errorNameRequired: "Full name is required.",
    errorNameLength: "Full name must not exceed 80 characters.",
    errorEmailInvalid: "Enter a valid email address.",
    errorPasswordLength: "Password must be between 12 and 72 bytes.",
    errorPasswordMismatch: "Passwords do not match.",
    successToast: "Administrator account created",
    footerNote: "One-time setup · Locks automatically after creation",
    haveAccount: "Already have an account? Sign in",
    switchLang: "عربي",
    switchLangLabel: "Switch language to Arabic",
    fieldNote: "This account will own initial workspace administration.",
  },
  ar: {
    badge: "الإعداد الأولي",
    title: "إنشاء حساب المسؤول الأول",
    subtitle: "أنشئ حساب المسؤول الرئيسي لبدء استخدام Momken Terminal.",
    loading: "جارٍ التحقق من حالة الإعداد…",
    alreadyTitle: "تم إعداد المسؤول مسبقًا",
    alreadyDesc:
      "اكتمل الإعداد الأولي وأُغلق تلقائيًا. سجّل الدخول ببيانات المسؤول للوصول إلى مساحة العمل.",
    goToLogin: "الانتقال لتسجيل الدخول",
    fullName: "الاسم الكامل",
    fullNamePlaceholder: "أحمد محمد",
    email: "البريد الإلكتروني",
    emailPlaceholder: "admin@example.com",
    password: "كلمة المرور",
    passwordPlaceholder: "12 حرفًا على الأقل",
    confirmPassword: "تأكيد كلمة المرور",
    confirmPasswordPlaceholder: "أعد إدخال كلمة المرور",
    showPassword: "إظهار كلمة المرور",
    hidePassword: "إخفاء كلمة المرور",
    ruleLength: "بين 12 و72 بايت",
    ruleMatch: "تطابق كلمتي المرور",
    submit: "إنشاء حساب المسؤول",
    submitting: "جارٍ إنشاء الحساب…",
    errorTitle: "تعذر إكمال الإعداد",
    errorCheck: "تعذر التحقق من حالة الإعداد. حاول مرة أخرى.",
    errorGeneric: "تعذر إنشاء حساب المسؤول.",
    errorNameRequired: "الاسم الكامل مطلوب.",
    errorNameLength: "يجب ألا يتجاوز الاسم الكامل 80 حرفًا.",
    errorEmailInvalid: "أدخل بريدًا إلكترونيًا صحيحًا.",
    errorPasswordLength: "يجب أن تكون كلمة المرور بين 12 و72 بايت.",
    errorPasswordMismatch: "كلمتا المرور غير متطابقتين.",
    successToast: "تم إنشاء حساب المسؤول بنجاح",
    footerNote: "إعداد لمرة واحدة · يُغلق تلقائيًا بعد الإنشاء",
    haveAccount: "لديك حساب بالفعل؟ تسجيل الدخول",
    switchLang: "EN",
    switchLangLabel: "التبديل إلى اللغة الإنجليزية",
    fieldNote: "سيتولى هذا الحساب الإدارة الأولية لمساحة العمل.",
  },
} satisfies Record<Locale, Record<string, string>>;

function localizedValidationMessage(
  field: "full_name" | "email" | "password" | "confirm_password",
  error: string,
  t: (typeof copy)[Locale],
): string {
  if (field === "full_name") {
    return error.includes("exceed") ? t.errorNameLength : t.errorNameRequired;
  }
  if (field === "email") return t.errorEmailInvalid;
  if (field === "password") return t.errorPasswordLength;
  return t.errorPasswordMismatch;
}

export default function SetupPage() {
  const [locale, setLocale] = useState<Locale>("en");
  const [status, setStatus] = useState<SetupStatus | null>(null);
  const [statusError, setStatusError] = useState("");
  const [fullName, setFullName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [fieldError, setFieldError] = useState<{
    field?: "full_name" | "email" | "password" | "confirm_password";
    message: string;
  } | null>(null);
  const [busy, setBusy] = useState(false);

  const t = copy[locale];
  const isRTL = locale === "ar";
  const passwordBytes = utf8ByteLength(password);
  const lengthValid =
    passwordBytes >= ADMIN_PASSWORD_MIN_BYTES &&
    passwordBytes <= ADMIN_PASSWORD_MAX_BYTES;
  const passwordsMatch =
    confirmPassword.length > 0 && password === confirmPassword;

  useEffect(() => {
    let active = true;
    fetch("/api/v1/auth/setup", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("Setup status unavailable");
        return (await response.json()) as SetupStatus;
      })
      .then((result) => {
        if (active) setStatus(result);
      })
      .catch(() => {
        if (active) setStatusError("unavailable");
      });
    return () => {
      active = false;
    };
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFieldError(null);

    const validation = validateAdminSetupInput(
      { full_name: fullName, email, password },
      confirmPassword,
    );
    if (!validation.ok) {
      setFieldError({
        field: validation.field,
        message: localizedValidationMessage(validation.field, validation.error, t),
      });
      return;
    }

    setBusy(true);
    try {
      const response = await fetch("/api/v1/auth/setup", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(validation.data),
      });
      const result = (await response.json().catch(() => null)) as {
        error?: string;
        field?: "full_name" | "email" | "password" | "confirm_password";
      } | null;

      if (!response.ok) {
        if (response.status === 409) {
          setStatus({ required: false, completed: true });
        }
        throw new Error(result?.error ?? t.errorGeneric);
      }

      toast.success(t.successToast);
      window.location.replace("/");
    } catch (cause) {
      setFieldError({
        message: cause instanceof Error ? cause.message : t.errorGeneric,
      });
    } finally {
      setBusy(false);
    }
  }

  return (
    <main
      lang={locale}
      dir={isRTL ? "rtl" : "ltr"}
      className="relative grid min-h-svh place-items-center overflow-hidden bg-muted/30 p-4"
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_top,var(--color-primary)/8%,transparent_55%)]"
      />
      <div className="relative w-full max-w-md space-y-3">
        <div className="flex items-center justify-between px-1">
          <Badge variant="outline" className="gap-1.5 bg-background/80 backdrop-blur-sm">
            <ShieldCheck className="size-3.5 text-primary" />
            {t.badge}
          </Badge>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label={t.switchLangLabel}
            onClick={() => setLocale((prev) => (prev === "en" ? "ar" : "en"))}
          >
            <Globe2 data-icon="inline-start" />
            {t.switchLang}
          </Button>
        </div>

        <Card className="w-full gap-0 overflow-hidden shadow-lg shadow-foreground/5">
          <CardHeader className="items-center gap-4 border-b px-6 py-8 text-center sm:px-8">
            <div className="grid size-14 place-items-center rounded-2xl bg-primary text-primary-foreground shadow-sm">
              <TerminalSquare className="size-7" />
            </div>
            <div className="space-y-1.5">
              <CardTitle className="text-2xl tracking-tight">
                {t.title}
              </CardTitle>
              <CardDescription>{t.subtitle}</CardDescription>
            </div>
          </CardHeader>

          <CardContent className="px-6 py-6 sm:px-8">
            {statusError ? (
              <Alert variant="destructive">
                <AlertTitle>{t.errorTitle}</AlertTitle>
                <AlertDescription>{t.errorCheck}</AlertDescription>
              </Alert>
            ) : status === null ? (
              <div className="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
                <Spinner />
                {t.loading}
              </div>
            ) : status.completed ? (
              <div className="space-y-5 py-2 text-center">
                <div className="mx-auto grid size-12 place-items-center rounded-full bg-accent text-accent-foreground">
                  <CheckCircle2 className="size-6" />
                </div>
                <div className="space-y-1.5">
                  <h2 className="text-base font-semibold">{t.alreadyTitle}</h2>
                  <p className="text-sm leading-6 text-muted-foreground">
                    {t.alreadyDesc}
                  </p>
                </div>
                <Link
                  href="/login"
                  className="inline-flex h-9 w-full items-center justify-center gap-2 rounded-lg bg-primary px-4 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/90"
                >
                  {t.goToLogin}
                  {isRTL ? (
                    <ArrowLeft className="size-4" />
                  ) : (
                    <ArrowRight className="size-4" />
                  )}
                </Link>
              </div>
            ) : (
              <form onSubmit={submit} noValidate>
                <FieldGroup>
                  <Field data-invalid={fieldError?.field === "full_name"}>
                    <FieldLabel htmlFor="setup-full-name">
                      {t.fullName}
                    </FieldLabel>
                    <InputGroup>
                      <InputGroupAddon align="inline-start">
                        <User className="size-4 text-muted-foreground" />
                      </InputGroupAddon>
                      <InputGroupInput
                        id="setup-full-name"
                        name="full_name"
                        type="text"
                        autoComplete="name"
                        value={fullName}
                        onChange={(event) => {
                          setFullName(event.target.value);
                          if (fieldError?.field === "full_name") setFieldError(null);
                        }}
                        placeholder={t.fullNamePlaceholder}
                        maxLength={ADMIN_FULL_NAME_MAX_LENGTH}
                        aria-invalid={fieldError?.field === "full_name"}
                        required
                      />
                    </InputGroup>
                  </Field>

                  <Field data-invalid={fieldError?.field === "email"}>
                    <FieldLabel htmlFor="setup-email">{t.email}</FieldLabel>
                    <InputGroup>
                      <InputGroupAddon align="inline-start">
                        <Mail className="size-4 text-muted-foreground" />
                      </InputGroupAddon>
                      <InputGroupInput
                        id="setup-email"
                        name="email"
                        type="email"
                        autoComplete="email"
                        value={email}
                        onChange={(event) => {
                          setEmail(event.target.value);
                          if (fieldError?.field === "email") setFieldError(null);
                        }}
                        placeholder={t.emailPlaceholder}
                        maxLength={ADMIN_EMAIL_MAX_LENGTH}
                        aria-invalid={fieldError?.field === "email"}
                        required
                      />
                    </InputGroup>
                    <FieldDescription>{t.fieldNote}</FieldDescription>
                  </Field>

                  <Field data-invalid={fieldError?.field === "password"}>
                    <FieldLabel htmlFor="setup-password">
                      {t.password}
                    </FieldLabel>
                    <InputGroup>
                      <InputGroupAddon align="inline-start">
                        <Lock className="size-4 text-muted-foreground" />
                      </InputGroupAddon>
                      <InputGroupInput
                        id="setup-password"
                        name="password"
                        type={showPassword ? "text" : "password"}
                        autoComplete="new-password"
                        value={password}
                        onChange={(event) => {
                          setPassword(event.target.value);
                          if (
                            fieldError?.field === "password" ||
                            fieldError?.field === "confirm_password"
                          ) {
                            setFieldError(null);
                          }
                        }}
                        placeholder={t.passwordPlaceholder}
                        aria-invalid={fieldError?.field === "password"}
                        required
                      />
                      <InputGroupAddon align="inline-end">
                        <InputGroupButton
                          type="button"
                          aria-label={
                            showPassword ? t.hidePassword : t.showPassword
                          }
                          onClick={() => setShowPassword((value) => !value)}
                        >
                          {showPassword ? <EyeOff /> : <Eye />}
                        </InputGroupButton>
                      </InputGroupAddon>
                    </InputGroup>
                  </Field>

                  <Field data-invalid={fieldError?.field === "confirm_password"}>
                    <FieldLabel htmlFor="setup-confirm-password">
                      {t.confirmPassword}
                    </FieldLabel>
                    <InputGroup>
                      <InputGroupAddon align="inline-start">
                        <Lock className="size-4 text-muted-foreground" />
                      </InputGroupAddon>
                      <InputGroupInput
                        id="setup-confirm-password"
                        name="confirm_password"
                        type={showConfirmPassword ? "text" : "password"}
                        autoComplete="new-password"
                        value={confirmPassword}
                        onChange={(event) => {
                          setConfirmPassword(event.target.value);
                          if (fieldError?.field === "confirm_password") {
                            setFieldError(null);
                          }
                        }}
                        placeholder={t.confirmPasswordPlaceholder}
                        aria-invalid={fieldError?.field === "confirm_password"}
                        required
                      />
                      <InputGroupAddon align="inline-end">
                        <InputGroupButton
                          type="button"
                          aria-label={
                            showConfirmPassword ? t.hidePassword : t.showPassword
                          }
                          onClick={() =>
                            setShowConfirmPassword((value) => !value)
                          }
                        >
                          {showConfirmPassword ? <EyeOff /> : <Eye />}
                        </InputGroupButton>
                      </InputGroupAddon>
                    </InputGroup>
                    <ul className="mt-2 space-y-1 text-xs">
                      <li
                        className={
                          "flex items-center gap-1.5 " +
                          (lengthValid
                            ? "text-primary"
                            : "text-muted-foreground")
                        }
                      >
                        <CheckCircle2 className="size-3.5 shrink-0" />
                        <span>
                          {t.ruleLength}
                          {password.length > 0 ? ` (${passwordBytes})` : ""}
                        </span>
                      </li>
                      <li
                        className={
                          "flex items-center gap-1.5 " +
                          (passwordsMatch
                            ? "text-primary"
                            : "text-muted-foreground")
                        }
                      >
                        <CheckCircle2 className="size-3.5 shrink-0" />
                        <span>{t.ruleMatch}</span>
                      </li>
                    </ul>
                  </Field>

                  {fieldError && (
                    <Alert variant="destructive">
                      <AlertTitle>{t.errorTitle}</AlertTitle>
                      <AlertDescription>
                        <FieldError>{fieldError.message}</FieldError>
                      </AlertDescription>
                    </Alert>
                  )}

                  <Button type="submit" className="mt-2 w-full" disabled={busy}>
                    {busy ? (
                      <Spinner data-icon="inline-start" />
                    ) : (
                      <ShieldCheck data-icon="inline-start" />
                    )}
                    {busy ? t.submitting : t.submit}
                  </Button>
                </FieldGroup>
              </form>
            )}
          </CardContent>

          <CardFooter className="flex-col justify-center gap-2 border-t bg-muted/20 px-6 py-4 sm:px-8">
            <p className="text-center text-xs text-muted-foreground">
              {t.footerNote}
            </p>
            <Link
              href="/login"
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              {t.haveAccount}
            </Link>
          </CardFooter>
        </Card>
      </div>
    </main>
  );
}
