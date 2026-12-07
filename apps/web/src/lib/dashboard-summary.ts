export type DashboardHost = {
  connection_type?: "ssh" | "agent" | "hybrid";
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
  const agents = hosts.filter((host) => host.connection_type === "agent" || host.connection_type === "hybrid");
  const ssh = hosts.filter((host) => host.connection_type !== "agent");
  const onlineAgents = agents.filter((host) => host.agent_online).length;
  return {
    total: hosts.length,
    ssh: ssh.length,
    agents: agents.length,
    onlineAgents,
    offlineAgents: agents.length - onlineAgents,
  };
}
