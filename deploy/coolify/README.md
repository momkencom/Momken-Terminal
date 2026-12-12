# Deploy Momken Terminal with Coolify

This is the Coolify-specific Docker Compose entry point. It keeps the existing production data volume names and builds the API and web images from this repository.

## Generate secrets automatically

Run this once on a trusted workstation or the Coolify host from the repository root:

```sh
bash deploy/coolify/generate-env.sh
```

The script creates `.env.coolify` with restrictive permissions (`0600`) and generates fresh cryptographically random values using OpenSSL:

- `POSTGRES_PASSWORD`: 64 hexadecimal characters
- `CREDENTIAL_ENCRYPTION_KEY`: exactly 64 hexadecimal characters
- `MCP_ADMIN_KEY`: exactly 64 hexadecimal characters
- `LOCAL_ADMIN_PASSWORD`: 64 hexadecimal characters

It also sets `MCP_PUBLIC_ORIGIN=https://terminal.momken.com`, `LOCAL_USER_EMAIL=admin@momken.com`, and `REGISTRATION_MODE=closed`.

The generator refuses to overwrite an existing file, preventing accidental password/key rotation. Keep the generated file securely backed up. Copy its values into the Coolify resource's Environment Variables; do not commit the file or paste secrets into GitHub. If you need to regenerate credentials intentionally, first understand the impact: changing the credential encryption key can make previously encrypted credentials unreadable, and changing database credentials requires a coordinated database update.

## Pre-deployment preflight

After generating `.env.coolify` and preparing the host prerequisites, run this read-only validation on the Docker host:

```sh
bash deploy/coolify/preflight.sh
```

It checks Docker/Compose availability, required secret formats and the exact public origin, all three external volumes, the SSH `known_hosts` file, and the rendered Compose configuration. It does not print secret values and does not start, stop, or modify containers. Set `ENV_FILE=/absolute/path/to/file` or `KNOWN_HOSTS_FILE=/absolute/path/to/known_hosts` to override the defaults.

## Coolify resource

1. Create a **Docker Compose** resource from the GitHub repository `dawoodalbarakani/Momken-Terminal`.
2. Select branch `main`.
3. Set the Compose file path to `deploy/coolify/compose.yaml`.
4. Set the web service as the only public service and expose container port `3000`.
5. Configure the public domain on the web service as `https://terminal.momken.com` with HTTPS enabled.
6. Add the generated values from `.env.coolify` to the Coolify resource Environment Variables. Keep the values private.
7. Ensure `MCP_PUBLIC_ORIGIN=https://terminal.momken.com` is present exactly as shown.

## Required environment variables

The generator supplies all required values:

- `POSTGRES_USER=momken_terminal`
- `POSTGRES_PASSWORD` (64 hexadecimal characters)
- `POSTGRES_DB=momken_terminal`
- `CREDENTIAL_ENCRYPTION_KEY` (exactly 64 hexadecimal characters; keep the original key backed up)
- `MCP_ADMIN_KEY` (64 hexadecimal characters)
- `MCP_PUBLIC_ORIGIN=https://terminal.momken.com`
- `LOCAL_USER_EMAIL=admin@momken.com`
- `LOCAL_ADMIN_PASSWORD` (64 hexadecimal characters)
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
- Confirm `https://terminal.momken.com` serves HTTPS and that `/healthz`, `/mcp`, `/oauth/*`, and `/.well-known/*` are routed through the web service.
- Verify OAuth metadata uses the exact `MCP_PUBLIC_ORIGIN`.
- Take a database backup and test restore procedures before production cutover.

The existing `deploy/production/compose.yaml` and Makefile deployment workflow remain unchanged. This Coolify Compose file is a separate deployment option; it does not itself create a Coolify resource or trigger a deployment.
