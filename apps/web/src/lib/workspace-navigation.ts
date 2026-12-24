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

export const primaryWorkspaceSections = ["connect", "hosts", "terminal", "files", "agents", "device", "docker", "databases", "processes", "secrets", "environment", "settings"] as const;

export type WorkspaceSection = (typeof primaryWorkspaceSections)[number];

export function getWorkspaceSectionFromSearch(search: string): WorkspaceSection | undefined {
  const candidate = new URLSearchParams(search).get("section");
  return primaryWorkspaceSections.find((section) => section === candidate);
}

export const workspaceRouteBySection: Record<WorkspaceSection, string> = {
  connect: "/connect",
  hosts: "/devices",
  terminal: "/terminal",
  files: "/files",
  agents: "/agents",
  device: "/operations/device",
  docker: "/operations/docker",
  databases: "/operations/databases",
  processes: "/operations/processes",
  secrets: "/security/secrets",
  environment: "/security/environment",
  settings: "/settings",
};

export function getWorkspaceSectionFromURL(
  pathname: string,
  search: string,
): WorkspaceSection | undefined {
  const fromSearch = getWorkspaceSectionFromSearch(search);
  if (fromSearch) return fromSearch;
  return (Object.entries(workspaceRouteBySection).find(([, path]) => path === pathname)?.[0] as WorkspaceSection | undefined);
}
