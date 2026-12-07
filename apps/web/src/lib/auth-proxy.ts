export function hasSessionCookie(value: string | undefined): boolean {
  return Boolean(value?.trim());
}

export function getLoginRedirectPath(pathname: string, search: string): string {
  const destination = `${pathname}${search}`;
  return `/login?next=${encodeURIComponent(destination)}`;
}
