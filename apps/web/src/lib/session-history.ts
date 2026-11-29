export type TerminalSessionHistoryItem = {
  id: string;
  host_id: string;
  host_name: string;
  state: string;
  started_at: string;
  ended_at?: string;
};

export function normalizeSessionHistory(value: unknown): TerminalSessionHistoryItem[] {
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  const items: TerminalSessionHistoryItem[] = [];
  for (const entry of value) {
    if (!entry || typeof entry !== 'object') continue;
    const item = entry as Record<string, unknown>;
    if (typeof item.id !== 'string' || !item.id || seen.has(item.id)) continue;
    if (typeof item.host_id !== 'string' || typeof item.host_name !== 'string' || typeof item.state !== 'string' || typeof item.started_at !== 'string') continue;
    if (!Number.isFinite(Date.parse(item.started_at))) continue;
    if (item.ended_at !== undefined && item.ended_at !== null && (typeof item.ended_at !== 'string' || !Number.isFinite(Date.parse(item.ended_at)))) continue;
    seen.add(item.id);
    items.push({ id: item.id, host_id: item.host_id, host_name: item.host_name, state: item.state, started_at: item.started_at, ...(typeof item.ended_at === 'string' ? { ended_at: item.ended_at } : {}) });
    if (items.length === 30) break;
  }
  return items;
}
