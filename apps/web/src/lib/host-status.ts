export type HostStatusInput = {
  connection_type?: "ssh" | "agent";
  agent_online?: boolean;
};

export type HostStatus = "saved" | "online" | "offline";

export function getHostStatus(host: HostStatusInput): HostStatus {
  if (host.connection_type !== "agent") return "saved";
  return host.agent_online ? "online" : "offline";
}
