export type AuthenticatedProfile = { name?: string | null; email?: string | null };

export function getProfileDisplayName(profile: AuthenticatedProfile): string {
  return profile.name?.trim() || profile.email?.trim() || "Admin";
}

export function getProfileInitials(name?: string | null, email?: string | null): string {
  const label = name?.trim() || email?.trim() || "Admin";
  const words = label.includes("@") ? label.split("@", 1)[0].split(/[._\s-]+/) : label.split(/\s+/);
  const parts = words.filter(Boolean).slice(0, 2);
  const initials = parts.length > 1 ? parts.map((word) => word[0]).join("") : (parts[0] ?? "").slice(0, 2);
  return initials.toUpperCase() || "A";
}
