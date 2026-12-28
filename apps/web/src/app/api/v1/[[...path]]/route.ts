import { NextRequest, NextResponse } from "next/server";
import { validateAdminSetupInput } from "@/lib/admin-setup";
import {
  attachSessionCookie,
  claimFirstAdmin,
  clearSessionCookie,
  createPreviewSession,
  deletePreviewSession,
  getPreviewSessionUser,
  isFirstAdminSetupRequired,
  isSameOriginRequest,
  verifyPreviewLogin,
} from "@/lib/admin-setup-store";

const HOP_BY_HOP_REQUEST_HEADERS = new Set([
  "connection",
  "content-length",
  "host",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
]);

const HOP_BY_HOP_RESPONSE_HEADERS = new Set([
  "connection",
  "content-encoding",
  "content-length",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
]);

const MAX_AUTH_BODY_BYTES = 8 * 1024;

function jsonNoStore(body: unknown, status: number): NextResponse {
  return NextResponse.json(body, {
    status,
    headers: { "Cache-Control": "no-store" },
  });
}

async function readJsonBody(
  request: NextRequest,
): Promise<{ ok: true; data: Record<string, unknown> } | { ok: false; response: NextResponse }> {
  const raw = await request.text();
  if (raw.length > MAX_AUTH_BODY_BYTES) {
    return {
      ok: false,
      response: jsonNoStore({ error: "Request body is too large." }, 413),
    };
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return {
        ok: false,
        response: jsonNoStore({ error: "Invalid JSON request body." }, 400),
      };
    }
    return { ok: true, data: parsed as Record<string, unknown> };
  } catch {
    return {
      ok: false,
      response: jsonNoStore({ error: "Invalid JSON request body." }, 400),
    };
  }
}

async function handlePreviewAuthFallback(
  request: NextRequest,
  suffix: string,
): Promise<NextResponse | null> {
  if (suffix === "/auth/setup" && request.method === "GET") {
    const required = isFirstAdminSetupRequired();
    return jsonNoStore(
      {
        required,
        completed: !required,
      },
      200,
    );
  }

  if (suffix === "/auth/setup" && request.method === "POST") {
    if (!isSameOriginRequest(request)) {
      return jsonNoStore({ error: "Cross-origin request rejected." }, 403);
    }
    const parsed = await readJsonBody(request);
    if (!parsed.ok) return parsed.response;

    const validation = validateAdminSetupInput({
      full_name: typeof parsed.data.full_name === "string" ? parsed.data.full_name : "",
      email: typeof parsed.data.email === "string" ? parsed.data.email : "",
      password: typeof parsed.data.password === "string" ? parsed.data.password : "",
    });
    if (!validation.ok) {
      return jsonNoStore({ error: validation.error, field: validation.field }, 400);
    }

    const claimed = claimFirstAdmin({
      fullName: validation.data.full_name,
      email: validation.data.email,
      password: validation.data.password,
    });
    if (!claimed.ok) {
      return jsonNoStore({ error: claimed.error }, 409);
    }

    const token = createPreviewSession(claimed.admin);
    const response = jsonNoStore(
      {
        authenticated: true,
        email: claimed.admin.email,
        name: claimed.admin.name,
        role: claimed.admin.role,
      },
      201,
    );
    attachSessionCookie(response, token);
    return response;
  }

  if (suffix === "/auth/registration" && request.method === "GET") {
    return jsonNoStore(
      {
        mode: "closed",
        enabled: false,
        invite_required: false,
        setup_required: isFirstAdminSetupRequired(),
      },
      200,
    );
  }

  if (suffix === "/auth/login" && request.method === "POST") {
    if (!isSameOriginRequest(request)) {
      return jsonNoStore({ error: "Cross-origin request rejected." }, 403);
    }
    const parsed = await readJsonBody(request);
    if (!parsed.ok) return parsed.response;

    const email = typeof parsed.data.email === "string" ? parsed.data.email : "";
    const password = typeof parsed.data.password === "string" ? parsed.data.password : "";
    const user = verifyPreviewLogin(email, password);
    if (!user) {
      return jsonNoStore({ error: "Email or password is incorrect." }, 401);
    }

    const token = createPreviewSession(user);
    const response = jsonNoStore(
      {
        authenticated: true,
        email: user.email,
        name: user.name,
        role: user.role,
      },
      200,
    );
    attachSessionCookie(response, token);
    return response;
  }

  if (suffix === "/auth/logout" && request.method === "POST") {
    if (!isSameOriginRequest(request)) {
      return jsonNoStore({ error: "Cross-origin request rejected." }, 403);
    }
    deletePreviewSession(request);
    const response = jsonNoStore({ authenticated: false }, 200);
    clearSessionCookie(response);
    return response;
  }

  if (suffix === "/auth/me" && request.method === "GET") {
    const user = getPreviewSessionUser(request);
    if (!user) {
      return jsonNoStore({ error: "Not authenticated." }, 401);
    }
    return jsonNoStore(
      {
        email: user.email,
        name: user.name,
        role: user.role,
      },
      200,
    );
  }

  return null;
}

async function proxyToBackend(
  request: NextRequest,
  context: { params: Promise<{ path?: string[] }> },
) {
  const { path = [] } = await context.params;
  const apiBase = (process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081").replace(/\/+$/, "");
  const suffix = path.length > 0 ? `/${path.map((segment) => encodeURIComponent(segment)).join("/")}` : "";
  const targetUrl = `${apiBase}/api/v1${suffix}${request.nextUrl.search}`;

  const headers = new Headers();
  request.headers.forEach((value, key) => {
    if (!HOP_BY_HOP_REQUEST_HEADERS.has(key.toLowerCase())) {
      headers.set(key, value);
    }
  });
  if (!headers.has("x-forwarded-proto")) {
    headers.set("x-forwarded-proto", request.nextUrl.protocol.replace(":", ""));
  }

  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  const bodyBuffer = hasBody ? await request.arrayBuffer() : undefined;

  try {
    const upstream = await fetch(targetUrl, {
      method: request.method,
      headers,
      body: hasBody ? bodyBuffer : undefined,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(10000),
    });

    const responseHeaders = new Headers();
    upstream.headers.forEach((value, key) => {
      const lower = key.toLowerCase();
      if (lower !== "set-cookie" && !HOP_BY_HOP_RESPONSE_HEADERS.has(lower)) {
        responseHeaders.set(key, value);
      }
    });
    for (const cookie of upstream.headers.getSetCookie()) {
      responseHeaders.append("Set-Cookie", cookie);
    }
    if (!responseHeaders.has("cache-control")) {
      responseHeaders.set("Cache-Control", "no-store");
    }

    return new NextResponse(upstream.body, {
      status: upstream.status,
      headers: responseHeaders,
    });
  } catch {
    const fallbackRequest = hasBody
      ? new NextRequest(request.url, {
          method: request.method,
          headers: request.headers,
          body: bodyBuffer,
        })
      : request;
    const fallback = await handlePreviewAuthFallback(fallbackRequest, suffix);
    if (fallback) return fallback;

    return jsonNoStore(
      {
        error:
          "Momken Terminal API backend (Go + PostgreSQL) is not running in this environment. Set API_INTERNAL_URL to connect to your backend server.",
      },
      503,
    );
  }
}

export const GET = proxyToBackend;
export const POST = proxyToBackend;
export const PUT = proxyToBackend;
export const PATCH = proxyToBackend;
export const DELETE = proxyToBackend;
export const HEAD = proxyToBackend;
export const OPTIONS = proxyToBackend;
