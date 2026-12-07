export type HostStatusInput = {
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
};

export type HostStatus = "saved" | "online" | "offline";

export function getHostStatus(host: HostStatusInput): HostStatus {
  if (host.connection_type === "agent") return host.agent_online ? "online" : "offline";
  if (host.connection_type === "hybrid" && host.agent_online) return "online";
  return "saved";
}
