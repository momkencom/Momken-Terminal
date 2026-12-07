import { NextResponse, type NextRequest } from "next/server";
import { getLoginRedirectPath, hasSessionCookie } from "@/lib/auth-proxy";

/** Optimistic page gate; the API remains responsible for validating every session. */
export function proxy(request: NextRequest) {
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
