import { NextResponse, type NextRequest } from "next/server";
import { getLoginRedirectPath, hasSessionCookie } from "@/lib/auth-proxy";
import { isFirstAdminSetupRequired } from "@/lib/admin-setup-store";

async function needsInitialAdminSetup(): Promise<boolean> {
  const apiBase = process.env.API_INTERNAL_URL?.trim().replace(/\/+$/, "");
  if (apiBase) {
    try {
      const response = await fetch(`${apiBase}/api/v1/auth/setup`, {
        cache: "no-store",
        signal: AbortSignal.timeout(2000),
      });
      if (response.ok) {
        const result = (await response.json()) as { required?: boolean };
        return result.required === true;
      }
    } catch {
      // Fall back to local setup state when upstream API is unreachable.
    }
  }
  return isFirstAdminSetupRequired();
}

/** Optimistic page gate; the API remains responsible for validating every session. */
export async function proxy(request: NextRequest) {
  const setupRequired = await needsInitialAdminSetup();
  if (setupRequired) {
    return NextResponse.redirect(new URL("/setup", request.url));
  }

  const session = request.cookies.get("momken_session")?.value;
  if (!hasSessionCookie(session)) {
    return NextResponse.redirect(
      new URL(
        getLoginRedirectPath(request.nextUrl.pathname, request.nextUrl.search),
        request.url,
      ),
    );
  }

  return NextResponse.next();
}

export const config = {
  matcher: ["/"],
};
