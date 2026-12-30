# syntax=docker/dockerfile:1.7

ARG NODE_VERSION=24
ARG PNPM_VERSION=11.17.0
ARG GO_VERSION=1.27

FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-alpine AS web-builder
ARG PNPM_VERSION
WORKDIR /src/web
RUN npm install -g "pnpm@${PNPM_VERSION}"
# pnpm reads the esbuild script allowlist during installation.
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build:dist

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS go-builder
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY configs/ ./configs/
COPY internal/ ./internal/
COPY web/embed.go web/pack.go web/ui.html ./web/
COPY --from=web-builder /src/web/dist ./web/dist
RUN cd web && go run pack.go
RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
    -o /out/yukinoticer ./cmd/yukinoticer

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S yukinoticer \
    && adduser -S -G yukinoticer -h /app yukinoticer \
    && mkdir -p /app/data /app/fonts /app/configs \
    && chown -R yukinoticer:yukinoticer /app

WORKDIR /app
COPY --from=go-builder /out/yukinoticer /usr/local/bin/yukinoticer
COPY --chown=yukinoticer:yukinoticer configs/config.example.yaml /app/configs/config.example.yaml

USER yukinoticer

EXPOSE 8080
VOLUME ["/app/configs", "/app/data", "/app/fonts"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/yukinoticer"]
