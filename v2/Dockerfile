# ---- Stage 1: Compilación estática en Go ----
FROM golang:1.24-alpine AS builder
WORKDIR /src

# Copia go.mod y go.sum primero para aprovechar caché y verificar checksums
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

# Compila binario estático reproducible sin CGO
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/ti-tickets ./cmd/server

# ---- Stage 2: Imagen mínima endurecida (sin compilador, usuario no-root) ----
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 10001 -S appgroup && \
    adduser -u 10001 -S appuser -G appgroup -h /app -s /sbin/nologin && \
    mkdir -p /app/uploads && \
    chown -R appuser:appgroup /app

WORKDIR /app
COPY --from=builder --chown=appuser:appgroup /out/ti-tickets /app/ti-tickets

USER 10001:10001
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/ti-tickets"]
