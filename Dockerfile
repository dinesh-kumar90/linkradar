# ── Base build stage ──────────────────────────────────────────
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app

# Copy go module files first for layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy all source
COPY . .

# Build argument to specify which service to compile
ARG SERVICE=gateway
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /service ./services/${SERVICE}/main.go

# ── Runtime stage ─────────────────────────────────────────────
FROM alpine:3.19

ARG SERVICE=gateway

RUN apk add --no-cache ca-certificates tzdata \
    && if [ "$SERVICE" = "lighthouse" ]; then apk add --no-cache nodejs npm chromium nss; npm install -g lighthouse@12.3.0; fi

WORKDIR /app

COPY --from=builder /service /app/service
COPY --from=builder /app/frontend /app/frontend

EXPOSE 8080 8081 8082 8083 8084 8085 3000

ENTRYPOINT ["/app/service"]
