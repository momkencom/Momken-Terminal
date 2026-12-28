export const ADMIN_FULL_NAME_MAX_LENGTH = 80;
export const ADMIN_EMAIL_MAX_LENGTH = 254;
export const ADMIN_PASSWORD_MIN_BYTES = 12;
export const ADMIN_PASSWORD_MAX_BYTES = 72;

export type AdminSetupInput = {
  full_name: string;
  email: string;
  password: string;
};

export type AdminSetupValidationResult =
  | {
      ok: true;
      data: {
        full_name: string;
        email: string;
        password: string;
      };
    }
  | {
      ok: false;
      field: "full_name" | "email" | "password" | "confirm_password";
      error: string;
    };

export function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

export function isValidAdminEmail(value: string): boolean {
  if (!value || value.length > ADMIN_EMAIL_MAX_LENGTH) return false;
  if (/\s/.test(value)) return false;
  const parts = value.split("@");
  if (parts.length !== 2) return false;
  const [local, domain] = parts;
  if (!local || !domain || local.length > 64) return false;
  if (!domain.includes(".") || domain.startsWith(".") || domain.endsWith(".")) {
    return false;
  }
  if (domain.includes("..")) return false;
  return true;
}

export function validateAdminSetupInput(
  input: Partial<AdminSetupInput>,
  confirmPassword?: string,
): AdminSetupValidationResult {
  const fullName = typeof input.full_name === "string" ? input.full_name.trim() : "";
  if (!fullName) {
    return { ok: false, field: "full_name", error: "Full name is required." };
  }
  if (fullName.length > ADMIN_FULL_NAME_MAX_LENGTH) {
    return {
      ok: false,
      field: "full_name",
      error: `Full name must not exceed ${ADMIN_FULL_NAME_MAX_LENGTH} characters.`,
    };
  }

  const email = typeof input.email === "string" ? input.email.trim().toLowerCase() : "";
  if (!isValidAdminEmail(email)) {
    return { ok: false, field: "email", error: "Enter a valid email address." };
  }

  const password = typeof input.password === "string" ? input.password : "";
  const byteLength = utf8ByteLength(password);
  if (byteLength < ADMIN_PASSWORD_MIN_BYTES || byteLength > ADMIN_PASSWORD_MAX_BYTES) {
    return {
      ok: false,
      field: "password",
      error: `Password must be between ${ADMIN_PASSWORD_MIN_BYTES} and ${ADMIN_PASSWORD_MAX_BYTES} bytes.`,
    };
  }

  if (confirmPassword !== undefined && password !== confirmPassword) {
    return {
      ok: false,
      field: "confirm_password",
      error: "Passwords do not match.",
    };
  }

  return {
    ok: true,
    data: {
      full_name: fullName,
      email,
      password,
    },
  };
}
