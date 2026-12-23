# News98 Go 後台
#
#   make build     打包前端（pnpm build）並編譯成單一執行檔 bin/news98-admin
#   make run       執行 bin/news98-admin（使用打包進去的前端）
#   make dev-api   開發：執行 Go API，/admin/ 頁面代理到 pnpm dev
#   make dev-web   開發：執行 Next.js dev server（http://localhost:3000/admin/）
#   make test      Go 測試 + 前端 lint
#
# 注意：Go 套件路徑只用 ./cmd/... ./internal/...，不要用 ./...，
# 否則 go 會掃描 web/node_modules。

GO      ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PKGS    := ./cmd/... ./internal/...
DIST    := internal/webui/dist

.PHONY: build web embed run dev-api dev-web test fmt clean

build: embed
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/news98-admin ./cmd/admin

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

embed: web
	find $(DIST) -mindepth 1 ! -name .gitkeep -delete
	cp -R web/out/. $(DIST)/

run:
	./bin/news98-admin

dev-api:
	WEB_DEV_URL=http://localhost:3000 $(GO) run ./cmd/admin

dev-web:
	cd web && pnpm dev

test:
	$(GO) vet $(PKGS)
	$(GO) test $(PKGS)
	cd web && pnpm lint

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin web/out web/.next
	find $(DIST) -mindepth 1 ! -name .gitkeep -delete
