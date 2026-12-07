export type ContainerIdentity = { name?: string; image?: string };

const DATABASE_MARKERS = [
  "postgres", "postgis", "mysql", "mariadb", "mongo", "redis",
  "couchdb", "cassandra", "clickhouse", "cockroach", "neo4j",
  "influxdb", "elasticsearch", "opensearch", "memcached",
];

export function isDatabaseContainer(container: ContainerIdentity): boolean {
  const identity = `${container.name ?? ""} ${container.image ?? ""}`.toLocaleLowerCase();
  if (!identity.trim()) return false;
  return DATABASE_MARKERS.some((marker) => identity.includes(marker));
}
