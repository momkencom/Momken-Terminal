export type DeviceTransport = {
  connection_type?: "ssh" | "agent" | "hybrid";
  agent_online?: boolean;
};

export function getDeviceConnectionLabel(device: DeviceTransport): string {
  if (device.connection_type === "hybrid") return "SSH + Agent";
  if (device.connection_type === "agent") return "Agent";
  return "SSH";
}

export function getDeviceConnectionStatus(device: DeviceTransport, locale: "ar" | "en"): string {
  if (device.connection_type === "agent") {
    return device.agent_online ? (locale === "ar" ? "Agent متصل" : "Agent online") : (locale === "ar" ? "غير متصل" : "Offline");
  }
  if (device.connection_type === "hybrid") {
    return device.agent_online ? (locale === "ar" ? "Agent متصل" : "Agent online") : (locale === "ar" ? "اتصال SSH الاحتياطي جاهز" : "SSH fallback ready");
  }
  return locale === "ar" ? "اتصال SSH جاهز" : "SSH ready";
}

export function usesAgentTransport(device: DeviceTransport): boolean {
  return device.connection_type === "agent" || (device.connection_type === "hybrid" && Boolean(device.agent_online));
}


export type SSHEnrollmentCandidate = {
  id: string;
  connection_type?: "ssh" | "agent" | "hybrid";
};

export function getSSHEnrollmentCandidates<T extends SSHEnrollmentCandidate>(devices: T[]): T[] {
  return devices.filter((device) => (device.connection_type ?? "ssh") === "ssh");
}

export function getAgentEnrollmentPayload(hostID: string): { host_id: string } | null {
  const normalized = hostID.trim();
  return normalized ? { host_id: normalized } : null;
}
