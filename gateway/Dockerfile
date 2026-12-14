# ---------- BUILDER ----------
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git

WORKDIR /app

# Копируем go-модули gateway
COPY go.mod go.sum ./
RUN go mod download

# Копируем весь код gateway
COPY . .

# Собираем бинарь (статический, без CGO)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/gateway ./cmd/gateway

# ---------- RUNNER ----------
FROM alpine:3.19

RUN apk add --no-cache wget ca-certificates

WORKDIR /app
COPY --from=builder /bin/gateway /app/gateway

EXPOSE 8080

ENTRYPOINT ["./gateway"]