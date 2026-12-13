# GeoMap Tools (tools.geomap.id) — satu image: API Go + SPA Vue.
# Tahap 1: build frontend. Tahap 2: build binary Go. Tahap 3: runtime minimal (non-root).

# ---- build frontend ----
FROM node:22-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
# Variabel VITE_* dibaca saat BUILD (bukan runtime), jadi harus dioper sebagai build arg.
# Diisi dari .env root lewat docker-compose (build.args). Default 1 = basemap Google aktif (0 = mati).
ARG VITE_ENABLE_GOOGLE_TILES=1
ENV VITE_ENABLE_GOOGLE_TILES=$VITE_ENABLE_GOOGLE_TILES
RUN npm run build

# ---- build backend ----
FROM golang:1.24-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /geomap ./cmd/server

# ---- runtime ----
# Alpine (bukan distroless) supaya healthcheck docker compose bisa memakai wget (busybox).
# Image dasar alpine sudah membawa ca-certificates-bundle (HTTPS ke DOKU & sumber persil).
FROM alpine:3.20
RUN addgroup -S geomap && adduser -S -G geomap -h /app geomap
WORKDIR /app
COPY --from=api /geomap /usr/local/bin/geomap
COPY --from=web /web/dist /app/dist
ENV PORT=8080 STATIC_DIR=/app/dist APP_ENV=production
EXPOSE 8080
USER geomap
ENTRYPOINT ["geomap"]
