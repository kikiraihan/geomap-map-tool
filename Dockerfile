# ---- build frontend ----
FROM node:22-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# ---- build backend ----
FROM golang:1.24-alpine AS api
WORKDIR /src
COPY backend/go.mod ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /geomap ./cmd/server

# ---- runtime ----
FROM gcr.io/distroless/static-debian12
COPY --from=api /geomap /app/geomap
COPY --from=web /web/dist /app/dist
ENV PORT=8080 STATIC_DIR=/app/dist
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/geomap"]
