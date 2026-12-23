# syntax=docker/dockerfile:1
#
# News98 Go 後台映像檔：前端（Next.js 靜態匯出）打包進 Go 執行檔，執行環境為 Ubuntu 26.04 LTS。
#
#   docker build -t news98-admin --build-arg VERSION=$(git describe --tags --always --dirty) .

# ---- 1. 前端：pnpm build → web/out ----
FROM node:24-bookworm-slim AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# ---- 2. Go：embed 前端並編譯靜態執行檔 ----
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=web /src/web/out/ ./internal/webui/dist/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/news98-admin ./cmd/admin

# ---- 3. 執行環境 ----
FROM ubuntu:26.04
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 --no-create-home --shell /usr/sbin/nologin news98
COPY --from=build /out/news98-admin /usr/local/bin/news98-admin
USER news98
ENV ADDR=:8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["news98-admin", "healthcheck"]
ENTRYPOINT ["news98-admin"]
