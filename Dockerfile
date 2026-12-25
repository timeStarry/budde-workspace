# syntax=docker/dockerfile:1.7
FROM node:22-alpine AS web-builder
WORKDIR /web
RUN corepack enable && corepack prepare pnpm@9.0.4 --activate
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache ca-certificates tzdata
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /web/dist ./web/dist
ARG VERSION=0.4.0
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/budde ./cmd/budde

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates tzdata zstd postgresql16-client \
    && addgroup -S -g 10001 budde \
    && adduser -S -u 10001 -G budde -H -s /sbin/nologin budde \
    && mkdir -p /var/lib/budde/blobs /var/lib/budde/staging /var/lib/budde/sync /var/lib/budde/imports \
    && chown -R budde:budde /var/lib/budde

COPY --from=builder /out/budde /usr/local/bin/budde
COPY --from=builder /src/web/dist /var/lib/budde/web/dist
USER budde:budde
WORKDIR /var/lib/budde

ENV BUDDE_WEB_DIST=/var/lib/budde/web/dist
# 8080: Workspace App + MCP | 8081: Isolated Share Gateway | 8082: No-Cookie Sandbox | 9090: Internal Ops
EXPOSE 8080 8081 8082 9090
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:9090/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/budde"]
CMD ["serve"]
