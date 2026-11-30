export function filterMonitoringRows<T>(
  rows: readonly T[],
  query: string,
  getSearchText: (row: T) => string,
): T[] {
  const normalized = query.trim().toLocaleLowerCase();
  if (!normalized) return [...rows];
  return rows.filter((row) => getSearchText(row).toLocaleLowerCase().includes(normalized));
}
