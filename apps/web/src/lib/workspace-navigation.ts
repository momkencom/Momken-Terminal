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
