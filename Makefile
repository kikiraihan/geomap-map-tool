# GeoMap KKPR — perintah pengembangan & operasional VPS (tools.geomap.web.id)
.PHONY: help install dev-backend dev-frontend build test test-integration run clean \
	check-env up down restart logs ps psql backup restore deploy rollback health version \
	grant password plans plan-price admin fmt-check ci

COMPOSE ?= docker compose
BACKUP_DIR ?= backups
TIMESTAMP := $(shell date +%Y%m%d-%H%M%S)
APP_PORT_ENV = $(shell [ -f .env ] && grep -E '^[[:space:]]*APP_PORT[[:space:]]*=' .env | tail -1 | sed -E 's/^[^=]*=//; s/\#.*$$//' | tr -d '"'\''[:space:]')
APP_PORT ?= $(if $(APP_PORT_ENV),$(APP_PORT_ENV),8085)
TEST_DB ?= postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable

help: ## Daftar perintah
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-18s\033[0m %s\n", $$1, $$2}'

install: ## Pasang dependensi frontend
	cd frontend && npm ci

# Jalankan backend API (port 8080) — terminal 1
# Tanpa DATABASE_URL: mode pengembangan tanpa akun & batas paket. Dengan DATABASE_URL: lengkap.
dev-backend: ## Backend lokal (:8080)
	cd backend && go run ./cmd/server -static ""

# Jalankan frontend Vite (port 5173, /api di-proxy ke :8080) — terminal 2
dev-frontend: ## Frontend Vite (:5173)
	cd frontend && npm run dev

build: ## Build frontend + binary
	cd frontend && npm run build
	cd backend && CGO_ENABLED=0 go build -o bin/geomap ./cmd/server

test: ## Unit test (test PostgreSQL dilewati)
	cd backend && go vet ./... && go test ./...
	cd frontend && npm test

test-integration: ## Semua test termasuk PostgreSQL: make test-integration TEST_DB=postgres://...
	cd backend && TOOLS_TEST_DATABASE_URL="$(TEST_DB)" go test -count=1 ./...

fmt-check:
	@cd backend && out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "Belum di-gofmt:"; echo "$$out"; exit 1; fi; echo "gofmt OK"

ci: fmt-check test-integration ## Cek CI secara lokal
	cd frontend && npm test && npm run build

# Jalankan hasil build (API + frontend) di http://localhost:8080
run: build ## Jalankan hasil build
	cd backend && ./bin/geomap -static ../frontend/dist

clean:
	rm -rf backend/bin frontend/dist

# ---- Docker / VPS ------------------------------------------------------------
check-env:
	@if [ ! -f .env ]; then cp .env.example .env; echo ".env dibuat dari .env.example — isi DB_PASSWORD, DOKU_*, lalu jalankan ulang."; exit 1; fi

up: check-env ## Build & jalankan stack
	$(COMPOSE) up -d --build --remove-orphans

down: ## Hentikan stack (volume aman)
	$(COMPOSE) down

restart: down up ## Restart stack

logs: ## Ikuti log
	$(COMPOSE) logs -f --tail=100

ps: ## Status container
	$(COMPOSE) ps

psql: ## psql ke database
	$(COMPOSE) exec db psql -U geomaptools -d geomaptools

backup: ## Backup DB ke backups/
	@mkdir -p $(BACKUP_DIR)
	$(COMPOSE) exec -T db pg_dump -U geomaptools -d geomaptools --clean --if-exists | gzip > $(BACKUP_DIR)/geomaptools-$(TIMESTAMP).sql.gz
	@echo "Backup: $(BACKUP_DIR)/geomaptools-$(TIMESTAMP).sql.gz"

restore: ## Restore DB: make restore FILE=backups/geomaptools-xxx.sql.gz
	@if [ -z "$(FILE)" ]; then echo "make restore FILE=..."; exit 1; fi
	$(COMPOSE) stop app
	gzip -cd $(FILE) | $(COMPOSE) exec -T db psql -U geomaptools -d geomaptools -v ON_ERROR_STOP=1 -q
	$(COMPOSE) start app

deploy: check-env ## [VPS] backup + pull + build + up + health check + auto-rollback
	./scripts/deploy.sh

rollback: ## [VPS] kembali ke commit sebelum deploy terakhir (atau SHA=...)
	./scripts/rollback.sh $(SHA)

health: ## Cek health app
	@curl -fsS --max-time 5 http://127.0.0.1:$(APP_PORT)/api/health && echo

version: ## Commit yang ter-deploy
	@git log -1 --format='%h %s (%ci)'

# ---- Admin (CLI di dalam container) -------------------------------------------
grant: ## Beri akses penuh manual: make grant EMAIL=a@b.c HOURS=24 NOTE="transfer BCA"
	$(COMPOSE) exec app geomap user:grant "$(EMAIL)" "$(HOURS)" $(NOTE)

password: ## Ganti password pengguna: make password EMAIL=a@b.c PASSWORD=...
	$(COMPOSE) exec app geomap user:password "$(EMAIL)" "$(PASSWORD)"

plans: ## Daftar paket & harga
	$(COMPOSE) exec app geomap plan:list

plan-price: ## Ubah harga: make plan-price CODE=daily PRICE=29000
	$(COMPOSE) exec app geomap plan:price "$(CODE)" "$(PRICE)"

ROLE ?= superadmin
admin: ## Buat/reset akun dashboard /admin: make admin EMAIL=a@b.c PASSWORD=... [ROLE=superadmin|finance|support]
	$(COMPOSE) exec app geomap admin:create "$(EMAIL)" "$(PASSWORD)" "$(ROLE)"
