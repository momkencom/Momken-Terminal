import { MAX_TERMINAL_TABS, type TerminalTab } from './terminal-tabs.ts';

export type TerminalWorkspaceState = { tabs: TerminalTab[]; activeId: string };
export const TERMINAL_WORKSPACE_STORAGE_KEY = 'momken-terminal.workspace.v1';

export function serializeTerminalWorkspace(state: TerminalWorkspaceState): string {
  return JSON.stringify({ version: 1, tabs: state.tabs.slice(0, MAX_TERMINAL_TABS).map(({ id, hostId, label }) => ({ id, hostId, label })), activeId: state.activeId });
}

export function parseTerminalWorkspace(raw: string | null): TerminalWorkspaceState | null {
  if (!raw || raw.length > 32_768) return null;
  try {
    const value: unknown = JSON.parse(raw);
    if (!value || typeof value !== 'object') return null;
    const candidate = value as { version?: unknown; tabs?: unknown; activeId?: unknown };
    if (candidate.version !== undefined && candidate.version !== 1) return null;
    if (!Array.isArray(candidate.tabs)) return null;
    const seen = new Set<string>();
    const tabs: TerminalTab[] = [];
    for (const item of candidate.tabs) {
      if (!item || typeof item !== 'object') continue;
      const tab = item as Record<string, unknown>;
      if (typeof tab.id !== 'string' || !tab.id || tab.id.length > 100 || seen.has(tab.id)) continue;
      if (typeof tab.hostId !== 'string' || tab.hostId.length > 200 || typeof tab.label !== 'string' || tab.label.length > 200) continue;
      seen.add(tab.id);
      tabs.push({ id: tab.id, hostId: tab.hostId, label: tab.label });
      if (tabs.length === MAX_TERMINAL_TABS) break;
    }
    const activeId = typeof candidate.activeId === 'string' && tabs.some((tab) => tab.id === candidate.activeId) ? candidate.activeId : tabs[0]?.id ?? '';
    return { tabs, activeId };
  } catch {
    return null;
  }
}
