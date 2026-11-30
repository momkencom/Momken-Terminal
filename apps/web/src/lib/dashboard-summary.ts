export type DashboardHost = {
  connection_type?: "ssh" | "agent";
  agent_online?: boolean;
};

export type DashboardSummary = {
  total: number;
  ssh: number;
  agents: number;
  onlineAgents: number;
  offlineAgents: number;
};

export function getDashboardSummary(hosts: readonly DashboardHost[]): DashboardSummary {
  const agents = hosts.filter((host) => host.connection_type === "agent");
  const onlineAgents = agents.filter((host) => host.agent_online).length;
  return {
    total: hosts.length,
    ssh: hosts.length - agents.length,
    agents: agents.length,
    onlineAgents,
    offlineAgents: agents.length - onlineAgents,
  };
}
