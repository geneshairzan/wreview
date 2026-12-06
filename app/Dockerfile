# Production image. Build context is app/: docker build -t app ./app
# Needs frontend/ and backend/ (cmd/server) to exist.
FROM node:22-alpine AS fe
WORKDIR /fe
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.23-alpine AS be
WORKDIR /be
COPY backend/go.* ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
WORKDIR /srv
COPY --from=be /out/server ./server
COPY --from=fe /fe/dist ./static
EXPOSE 8080
CMD ["./server"]
