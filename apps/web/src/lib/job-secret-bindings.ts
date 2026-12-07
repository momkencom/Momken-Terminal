export type JobSecret = {
  id: string;
  name: string;
  scope: string;
  scope_ref: string;
  environment: string;
};

export function getJobEligibleSecrets(secrets: JobSecret[], hostID: string, environment: string): JobSecret[] {
  if (!hostID) return [];
  return secrets.filter((secret) => {
    const environmentMatches = !secret.environment || secret.environment === environment;
    const scopeMatches = secret.scope === "global"
      || (secret.scope === "device" && secret.scope_ref === hostID)
      || (secret.scope === "environment" && secret.scope_ref === "" && !!environment && secret.environment === environment);
    return environmentMatches && scopeMatches;
  });
}

export function buildJobSecretRefs(selectedBySecretID: Record<string, string>, secrets: JobSecret[]): Record<string, string> {
  const byID = new Map(secrets.map((secret) => [secret.id, secret]));
  const refs: Record<string, string> = {};
  for (const [id, variable] of Object.entries(selectedBySecretID)) {
    if (!variable.trim()) continue;
    if (!/^[A-Za-z_][A-Za-z0-9_]{0,127}$/.test(variable)) throw new Error("Invalid environment variable name");
    if (!byID.has(id)) throw new Error("Selected secret is not available for this device and environment");
    if (Object.prototype.hasOwnProperty.call(refs, variable)) throw new Error("Environment variable names must be unique");
    refs[variable] = `vault://secrets/${id}`;
  }
  if (Object.keys(refs).length > 64) throw new Error("At most 64 secrets can be attached to a job");
  return refs;
}
