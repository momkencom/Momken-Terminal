# Deploy Momken Terminal with Coolify

This is the Coolify-specific Docker Compose entry point. It keeps the existing production data volume names and builds the API and web images from this repository.

## Coolify resource

1. Create a **Docker Compose** resource from the GitHub repository `dawoodalbarakani/Momken-Terminal`.
2. Select branch `main`.
3. Set the Compose file path to `deploy/coolify/compose.yaml`.
4. Set the web service as the only public service and expose container port `3000`.
5. Configure the public domain on the web service with HTTPS enabled. Do not publish the API or PostgreSQL ports.
6. Set the required environment variables below in the Coolify resource. Use generated, unique values; never commit secrets.

## Required environment variables

- `POSTGRES_USER`
- `POSTGRES_PASSWORD` (at least 20 random characters)
- `POSTGRES_DB`
- `CREDENTIAL_ENCRYPTION_KEY` (exactly 64 hexadecimal characters; keep the original key backed up)
- `MCP_PUBLIC_ORIGIN` (exact HTTPS origin, e.g. `https://terminal.example.com`)

Recommended:
- `LOCAL_USER_EMAIL`
- `LOCAL_ADMIN_PASSWORD` (at least 16 characters; retain it securely if the application bootstrap requires it)
- `MCP_ADMIN_KEY` (64 hexadecimal characters if headless MCP administration is needed)
- `REGISTRATION_MODE=closed`

Optional SMTP and monitoring settings are listed in `.env.production.example`. Coolify injects these values into the Compose interpolation environment; this file intentionally does not depend on a server-side `.env.production` file.

## Persistent volumes and safe first deployment

The Compose file declares the three existing production volumes as **external** so that a new Coolify project name cannot silently create empty replacements:

- `momken-terminal-production-pgdata`
- `momken-terminal-production-preview-artifacts`
- `momken-terminal-production-ephemeral-downloads`

Before first deployment, ensure these volumes already exist on the Docker host. For a genuinely new installation, create them once on the host:

```sh
docker volume create momken-terminal-production-pgdata
docker volume create momken-terminal-production-preview-artifacts
docker volume create momken-terminal-production-ephemeral-downloads
```

Do not create an empty replacement volume if production data already exists. Confirm the existing volume names and take a verified PostgreSQL backup before switching deployment ownership to Coolify.

## SSH known_hosts prerequisite

The API mounts `/etc/momken-terminal/ssh/known_hosts` read-only at `/home/app/.ssh/known_hosts`. Create that host file on the Coolify Docker host and populate it only with independently verified SSH host keys. Ensure the file is readable by the container's non-root user (UID 1001). Do not disable host-key checking or trust unverified keys.

## Deployment and verification

- Deploy from Coolify only after the required variables, persistent volumes, and SSH known_hosts file are in place.
- Confirm `db`, `api`, and `web` become healthy.
- Confirm the public web domain serves HTTPS and that `/healthz`, `/mcp`, `/oauth/*`, and `/.well-known/*` are routed through the web service.
- Verify OAuth metadata uses the exact `MCP_PUBLIC_ORIGIN`.
- Take a database backup and test restore procedures before production cutover.

The existing `deploy/production/compose.yaml` and Makefile deployment workflow remain unchanged. This Coolify Compose file is a separate deployment option; it does not itself create a Coolify resource or trigger a deployment.
