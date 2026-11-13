# syntax=docker/dockerfile:1

FROM golang:1.26.11-alpine AS builder
WORKDIR /src
ARG VERSION=0.1.0
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/mcp-noderings ./cmd/mcp-noderings

FROM alpine:3.21
RUN apk add --no-cache ca-certificates \
    && adduser -D -u 1000 -H -s /sbin/nologin mcp
USER 1000:1000
WORKDIR /app
COPY --from=builder --chown=1000:1000 /out/mcp-noderings /app/mcp-noderings
ENV NRMCP_OBSERVABILITY_HEALTHZADDRESS=localhost:8081
EXPOSE 8000 8081 8082
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8081/healthz || exit 1
ENTRYPOINT ["/app/mcp-noderings"]
CMD ["-t", "streamable-http", "--address", ":8000"]
