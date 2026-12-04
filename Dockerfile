# syntax=docker/dockerfile:1
#
# Multi-stage Docker build for chatApp (Go)
#
#   Stage 1 : development  - dev image used by docker-compose (hot-reload friendly)
#   Stage 2 : builder      - compiles a statically-linked Linux binary
#   Stage 3 : release      - minimal scratch image (binary + SSL certs only)
#
# Production build (smallest image):
#   DOCKER_BUILDKIT=1 docker build -t chatapp .          # -> release stage
#
# Dev build (used by docker-compose.yml, target: development):
#   docker compose build chatappapi
#
# Run:
#   docker run --env-file .env -p 7700:7700 chatapp

# =====================================================================
# Stage 1: development  (docker-compose target: development)
# =====================================================================
FROM golang:1.26-alpine AS development

RUN apk add --no-cache ca-certificates git

WORKDIR /app

# Cache dependencies separately.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

EXPOSE 7700

CMD ["go", "run", "./cmd/"]

# =====================================================================
# Stage 2: builder  (production binary)
# =====================================================================
FROM golang:1.26-alpine AS builder

# CA certificates are required by Go for outbound TLS (MinIO, Swagger, DB SSL).
# git is required to fetch some Go modules.
# tzdata provides timezone data for correct log timestamps.
RUN apk add --no-cache ca-certificates git tzdata

WORKDIR /app

# --- dependency layer (cached when go.mod/go.sum are unchanged) ---
COPY go.mod go.sum ./
RUN go mod download

# --- build-time secret (optional) -----------------------------------
# Example: pass a token for a private Go module proxy via a Docker secret.
#   DOCKER_BUILDKIT=1 docker build \
#       --secret id=goprivate,src=$HOME/.netrc \
#       -t chatapp .
#
# Uncomment the next block when you need it:
# RUN --mount=type=secret,id=goprivate,dst=/root/.netrc,mode=0600 \
#     go mod download
# --------------------------------------------------------------------

# --- copy source and build a static binary ---
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /server ./cmd/

# Writable module cache directory (copied to scratch so the non-root user
# has somewhere for Go to write its cache at runtime if needed).
RUN mkdir -p /gocache /gomodcache && chmod 777 /gocache /gomodcache

# =====================================================================
# Stage 3: release  (final image kept as small as possible)
# =====================================================================
FROM scratch

# Run as a non-root user (scratch has no /etc/passwd, so use a numeric uid).
USER 65534:65534

# Go module cache (writable by the non-root user).
ENV GOCACHE=/gocache
ENV GOMODCACHE=/gomodcache
ENV HOME=/tmp

# SSL certificates for outbound TLS connections.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Timezone data so log timestamps are correct.
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Writable Go cache directories.
COPY --from=builder /gocache /gocache
COPY --from=builder /gomodcache /gomodcache

# The compiled static binary.
COPY --from=builder /server /server

EXPOSE 7700

ENTRYPOINT ["/server"]
