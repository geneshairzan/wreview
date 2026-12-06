# Production image. Build context is app/: docker build -t wreview ./app
FROM node:22-alpine AS fe
WORKDIR /fe
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.25-alpine AS be
WORKDIR /be
COPY backend/go.* ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
# ca-certificates: the server calls SENTRA (and SMTP) over TLS.
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
WORKDIR /srv
COPY --from=be /out/server ./server
COPY --from=fe /fe/dist ./static
COPY db/migrations ./migrations
ENV MIGRATIONS_DIR=/srv/migrations STATIC_DIR=/srv/static PORT=8080
USER app
# PORT is the listen port; override it at run time. EXPOSE only documents the default.
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" >/dev/null || exit 1
CMD ["./server"]
