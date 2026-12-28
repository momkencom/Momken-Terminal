import {
  createHash,
  randomBytes,
  scryptSync,
  timingSafeEqual,
} from "node:crypto";
import type { NextRequest, NextResponse } from "next/server";

const SESSION_COOKIE_NAME = "momken_session";
const SESSION_LIFETIME_SECONDS = 30 * 24 * 60 * 60;

type PasswordRecord = {
  saltHex: string;
  hashHex: string;
};

type AdminAccount = {
  email: string;
  fullName: string;
  password: PasswordRecord;
  role: "admin";
  createdAt: string;
};

type SessionRecord = {
  email: string;
  name: string;
  role: "admin";
  expiresAt: number;
};

type PreviewAuthStore = {
  admin: AdminAccount | null;
  sessions: Map<string, SessionRecord>;
};

const globalKey = "__momken_preview_auth_store__";

function getStore(): PreviewAuthStore {
  const target = globalThis as typeof globalThis & {
    [globalKey]?: PreviewAuthStore;
  };
  if (!target[globalKey]) {
    target[globalKey] = {
      admin: null,
      sessions: new Map<string, SessionRecord>(),
    };
  }
  return target[globalKey];
}

function hashPassword(password: string): PasswordRecord {
  const salt = randomBytes(16);
  const hash = scryptSync(password, salt, 64);
  return {
    saltHex: salt.toString("hex"),
    hashHex: hash.toString("hex"),
  };
}

function verifyPasswordHash(password: string, record: PasswordRecord): boolean {
  const salt = Buffer.from(record.saltHex, "hex");
  const expected = Buffer.from(record.hashHex, "hex");
  const actual = scryptSync(password, salt, expected.length);
  return actual.length === expected.length && timingSafeEqual(actual, expected);
}

function safeCompareString(a: string, b: string): boolean {
  const digestA = createHash("sha256").update(a).digest();
  const digestB = createHash("sha256").update(b).digest();
  return timingSafeEqual(digestA, digestB);
}

function hashSessionToken(token: string): string {
  return createHash("sha256").update(token).digest("hex");
}

export function isFirstAdminSetupRequired(): boolean {
  return getStore().admin === null;
}

export function claimFirstAdmin(params: {
  fullName: string;
  email: string;
  password: string;
}): { ok: true; admin: { email: string; name: string; role: "admin" } } | { ok: false; error: string } {
  const store = getStore();
  if (store.admin !== null) {
    return {
      ok: false,
      error: "An administrator account has already been created.",
    };
  }

  const normalizedEmail = params.email.trim().toLowerCase();
  const normalizedName = params.fullName.trim();
  store.admin = {
    email: normalizedEmail,
    fullName: normalizedName,
    password: hashPassword(params.password),
    role: "admin",
    createdAt: new Date().toISOString(),
  };
  return {
    ok: true,
    admin: {
      email: normalizedEmail,
      name: normalizedName,
      role: "admin",
    },
  };
}

export function verifyPreviewLogin(
  email: string,
  password: string,
): { email: string; name: string; role: "admin" } | null {
  const normalizedEmail = email.trim().toLowerCase();
  if (!normalizedEmail || !password) return null;

  const admin = getStore().admin;
  if (!admin) return null;
  if (!safeCompareString(normalizedEmail, admin.email)) return null;
  if (!verifyPasswordHash(password, admin.password)) return null;
  return { email: admin.email, name: admin.fullName, role: admin.role };
}

export function createPreviewSession(user: {
  email: string;
  name: string;
  role: "admin";
}): string {
  const token = randomBytes(32).toString("base64url");
  const tokenHash = hashSessionToken(token);
  getStore().sessions.set(tokenHash, {
    email: user.email,
    name: user.name,
    role: user.role,
    expiresAt: Date.now() + SESSION_LIFETIME_SECONDS * 1000,
  });
  return token;
}

export function getPreviewSessionUser(request: NextRequest): SessionRecord | null {
  const token = request.cookies.get(SESSION_COOKIE_NAME)?.value;
  if (!token) return null;
  const store = getStore();
  const tokenHash = hashSessionToken(token);
  const record = store.sessions.get(tokenHash);
  if (!record) return null;
  if (Date.now() > record.expiresAt) {
    store.sessions.delete(tokenHash);
    return null;
  }
  return record;
}

export function deletePreviewSession(request: NextRequest): void {
  const token = request.cookies.get(SESSION_COOKIE_NAME)?.value;
  if (!token) return;
  getStore().sessions.delete(hashSessionToken(token));
}

export function attachSessionCookie(response: NextResponse, token: string): void {
  response.headers.append(
    "Set-Cookie",
    `${SESSION_COOKIE_NAME}=${token}; Path=/; Max-Age=${SESSION_LIFETIME_SECONDS}; HttpOnly; Secure; SameSite=None; Partitioned`,
  );
}

export function clearSessionCookie(response: NextResponse): void {
  response.headers.append(
    "Set-Cookie",
    `${SESSION_COOKIE_NAME}=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=None; Partitioned`,
  );
}

export function isSameOriginRequest(request: NextRequest): boolean {
  const secFetchSite = request.headers.get("sec-fetch-site");
  if (secFetchSite && secFetchSite.toLowerCase() === "cross-site") {
    return false;
  }

  const expectedHost = (
    request.headers.get("x-forwarded-host")?.split(",")[0] ??
    request.headers.get("host") ??
    ""
  )
    .trim()
    .toLowerCase();

  const candidate = request.headers.get("origin") ?? request.headers.get("referer");
  if (!candidate) {
    return Boolean(request.headers.get("x-requested-with"));
  }
  if (candidate.toLowerCase() === "null") {
    return false;
  }
  try {
    const parsed = new URL(candidate);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return false;
    return Boolean(expectedHost) && parsed.host.toLowerCase() === expectedHost;
  } catch {
    return false;
  }
}
