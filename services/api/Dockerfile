FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/api/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/momken-terminal-api ./cmd/api
FROM debian:bookworm-slim
ENV DEBIAN_FRONTEND=noninteractive HOME=/home/app
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl libstdc++6 openjdk-17-jre-headless postgresql-client && rm -rf /var/lib/apt/lists/* && groupadd --gid 1001 app && useradd --uid 1001 --gid 1001 --create-home --home-dir /home/app --shell /usr/sbin/nologin app && install -d -o 1001 -g 1001 /var/lib/momken-terminal/ephemeral-downloads /workspace/momken-health/artifacts/compose-previews /home/app/.ssh /home/app/.gradle
WORKDIR /app
COPY --from=build --chown=1001:1001 /out/momken-terminal-api /app/momken-terminal-api
COPY --chown=1001:1001 services/api/migrations/ /app/migrations/
COPY --chown=1001:1001 deploy/scripts/db-migrate.sh /app/db-migrate.sh
RUN chmod 0755 /app/db-migrate.sh
ENV API_ADDR=0.0.0.0:8081 MIGRATIONS_DIR=/app/migrations HOME=/home/app
USER 1001:1001
EXPOSE 8081
ENTRYPOINT ["/app/db-migrate.sh"]
CMD ["/app/momken-terminal-api"]
