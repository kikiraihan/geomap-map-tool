# GeoMap KKPR — perintah pengembangan
.PHONY: install dev-backend dev-frontend build test run clean

install:
	cd frontend && npm ci

# Jalankan backend API (port 8080) — terminal 1
dev-backend:
	cd backend && go run ./cmd/server -static ""

# Jalankan frontend Vite (port 5173, /api di-proxy ke :8080) — terminal 2
dev-frontend:
	cd frontend && npm run dev

build:
	cd frontend && npm run build
	cd backend && CGO_ENABLED=0 go build -o bin/geomap ./cmd/server

test:
	cd backend && go vet ./... && go test ./...
	cd frontend && npm test

# Jalankan hasil build (API + frontend) di http://localhost:8080
run: build
	cd backend && ./bin/geomap -static ../frontend/dist

clean:
	rm -rf backend/bin frontend/dist
