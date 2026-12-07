export type WorkspaceItem<T extends string = string> = {
  id: T;
  label: string;
  keywords?: readonly string[];
};

export function getWorkspaceItem<T extends string>(
  items: readonly WorkspaceItem<T>[],
  id: string,
): WorkspaceItem<T> | undefined {
  return items.find((item) => item.id === id);
}

export function filterWorkspaceItems<T extends string>(
  items: readonly WorkspaceItem<T>[],
  query: string,
): WorkspaceItem<T>[] {
  const normalized = query.trim().toLocaleLowerCase();
  if (!normalized) return [...items];
  return items.filter((item) =>
    [item.label, ...(item.keywords ?? [])].some((value) =>
      value.toLocaleLowerCase().includes(normalized),
    ),
  );
}

export const primaryWorkspaceSections = ["connect", "hosts", "agents", "device", "docker", "databases", "processes", "secrets", "environment", "settings"] as const;

export type WorkspaceSection = (typeof primaryWorkspaceSections)[number];

export function getWorkspaceSectionFromSearch(search: string): WorkspaceSection | undefined {
  const candidate = new URLSearchParams(search).get("section");
  return primaryWorkspaceSections.find((section) => section === candidate);
}
