# News98 Go 後台
#
#   make build     打包前端（pnpm build）並編譯成單一執行檔 bin/news98-admin
#   make run       執行 bin/news98-admin（使用打包進去的前端）
#   make dev-api   開發：執行 Go API，/admin/ 頁面代理到 pnpm dev
#   make dev-web   開發：執行 Next.js dev server（http://localhost:3000/admin/）
#   make test      Go 測試 + 前端 lint
#   make db-up     啟動本機 PostgreSQL（docker compose）
#   make migrate   套用 schema migration（internal/migrate/sql/）
#   make db-seed   清空並寫入本機測試資料（dev/seed.sql；帳號 admin / admin），並把 dev/images/ 複製到 UPLOAD_ROOT
#   make db-down   停止本機 PostgreSQL（保留資料）
#   make docker    建置 Docker 映像檔 news98-admin:$(VERSION)
#
# 若有 .env，其中的變數會匯出給 make run / make dev-api。
#
# 注意：Go 套件路徑只用 ./cmd/... ./internal/...，不要用 ./...，
# 否則 go 會掃描 web/node_modules。

GO      ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PKGS    := ./cmd/... ./internal/...
DIST    := internal/webui/dist
# 上傳圖片的目錄；.env 有設定 UPLOAD_ROOT 時以 .env 為準。
UPLOAD_ROOT ?= storage/images

ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: build web embed run dev-api dev-web test fmt clean db-up db-down db-psql migrate db-seed docker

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

db-up:
	docker compose up -d --wait db

migrate:
	$(GO) run ./cmd/admin migrate

db-seed: migrate
	docker compose exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -q -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"' < dev/seed.sql
	mkdir -p $(UPLOAD_ROOT)
	cp -Rn dev/images/. $(UPLOAD_ROOT)/

db-down:
	docker compose stop db

db-psql:
	docker compose exec db sh -c 'psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"'

docker:
	docker build -t news98-admin:$(VERSION) --build-arg VERSION=$(VERSION) .

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin web/out web/.next
	find $(DIST) -mindepth 1 ! -name .gitkeep -delete
