export type TerminalTab = { id: string; hostId: string; label: string };
export const MAX_TERMINAL_TABS = 8;

export function addTerminalTab(tabs: TerminalTab[], tab: TerminalTab): TerminalTab[] {
  if (tabs.length >= MAX_TERMINAL_TABS || tabs.some((item) => item.id === tab.id)) return tabs;
  return [...tabs, tab];
}

export function closeTerminalTab(tabs: TerminalTab[], closingId: string, activeId: string) {
  const index = tabs.findIndex((tab) => tab.id === closingId);
  if (index < 0) return { tabs, activeId };
  const nextTabs = tabs.filter((tab) => tab.id !== closingId);
  if (activeId !== closingId) return { tabs: nextTabs, activeId };
  const nextActive = nextTabs[Math.min(index, nextTabs.length - 1)]?.id ?? "";
  return { tabs: nextTabs, activeId: nextActive };
}
