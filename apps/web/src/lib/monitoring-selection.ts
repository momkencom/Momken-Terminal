export type MonitoringHost = { id: string };

export function getMonitoringHosts<T extends MonitoringHost>(hosts: readonly T[]): T[] {
  return [...hosts];
}

export function resolveMonitorHostID(
  hosts: readonly MonitoringHost[],
  selectedHostID: string,
): string {
  return hosts.some((host) => host.id === selectedHostID)
    ? selectedHostID
    : hosts[0]?.id ?? "";
}
