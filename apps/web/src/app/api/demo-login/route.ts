import { NextResponse } from "next/server";

export async function POST(request: Request) {
  if (process.env.DEMO_LOGIN_ENABLED !== "true" || process.env.NODE_ENV !== "development") {
    return NextResponse.json({ error: "Demo login is disabled" }, { status: 404 });
  }

  const email = process.env.DEMO_LOGIN_EMAIL?.trim();
  const password = process.env.DEMO_LOGIN_PASSWORD;
  if (!email || !password) {
    return NextResponse.json({ error: "Demo login credentials are not configured" }, { status: 503 });
  }

  const apiBase = process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081";
  try {
    const upstream = await fetch(`${apiBase}/api/v1/auth/login`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Forwarded-Proto": request.headers.get("x-forwarded-proto") ?? "https",
      },
      body: JSON.stringify({ email, password }),
      cache: "no-store",
    });
    const body = await upstream.text();
    const response = new NextResponse(body, {
      status: upstream.status,
      headers: { "Content-Type": upstream.headers.get("content-type") ?? "application/json", "Cache-Control": "no-store" },
    });
    for (const cookie of upstream.headers.getSetCookie()) response.headers.append("Set-Cookie", cookie);
    return response;
  } catch {
    return NextResponse.json({ error: "Could not reach the development API" }, { status: 502 });
  }
}
