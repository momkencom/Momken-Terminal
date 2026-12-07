# Momken Terminal — Environment Separation

## Environments

| Concern | Development | Production |
|---|---|---|
| Web | Next.js dev server, systemd user service | Next.js standalone container |
| API | go run, systemd user service | Go API container |
| PostgreSQL | Dedicated development volume | Dedicated production volume |
| Database endpoint | 127.0.0.1:5434 | Compose-only db:5432 |
| Web endpoint | 127.0.0.1:3200 | 127.0.0.1:3001 behind Caddy |
| Public domain | https://dev.terminal.momken.com | https://terminal.momken.com |
| Secrets | .env (ignored by Git) | .env.production (ignored by Git) |

Production Caddy remains a containerized TLS reverse proxy and sends terminal.momken.com to the production web container on loopback port 3001. Development binds only to loopback port 3200 and is routed by the host Nginx virtual host for dev.terminal.momken.com. Production remains isolated on port 3001.

## First-time setup

1. Keep .env for development and .env.production for production. Both are private, mode 0600, and excluded from Git.
2. Start isolated development PostgreSQL: docker compose --env-file .env -f deploy/development/compose.yaml up -d
3. Run deploy/scripts/dev-up.sh. It installs the development systemd user units and starts the local API and web services.
4. Build and start production using deploy/scripts/deploy-production.sh.
5. Production schema migrations are applied by the API container before the API starts. The migration runner safely baselines the existing fully-migrated schema once, then tracks future SQL migrations.

## Development access through SSH

On the client device, create a local forward to the development web port:

ssh -N -L 3200:127.0.0.1:3200 barakanid@<development-server>

Then open http://127.0.0.1:3200 on that same client device. Next.js server-side rewrites reach API port 8081 on the server; do not expose API or PostgreSQL ports publicly. For database work only, add -L 5434:127.0.0.1:5434.

## Schema synchronization and deployment

- Add a numbered SQL migration under services/api/migrations/.
- The same deploy/scripts/db-migrate.sh runner applies pending migrations to development before the local API starts and to production before the container API starts.
- Test each migration on development first. A second run must be a no-op.
- deploy/scripts/deploy-production.sh backs up the running production database before rebuilding/recreating application containers, then waits for health checks and verifies the public domain.
- Development and production rows are intentionally not synchronized. No automatic production-to-development or development-to-production data copy is permitted. If a sanitized production snapshot is needed for debugging, create and approve a separate explicit restore workflow.

## Rollback

- The pre-split production database dump is stored outside the repository under /home/barakanid/backups/momken-terminal/.
- The previous PostgreSQL data volume is retained as momken-terminal-pgdata; do not prune or delete it as part of normal deployments.
- Before destructive database migrations, take and verify a fresh pg_dump and prepare a tested rollback plan.
