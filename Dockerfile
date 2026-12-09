# syntax=docker/dockerfile:1.7

FROM golang:1.22-alpine AS builder

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /bin/vaultline ./cmd/vaultline
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /bin/vaultctl ./cmd/vaultctl

FROM alpine:3.20 AS runtime

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 vaultline

WORKDIR /app

COPY --from=builder /bin/vaultline /usr/local/bin/vaultline
COPY --from=builder /bin/vaultctl /usr/local/bin/vaultctl
COPY --from=builder /app/app.env /app/app.env
COPY --from=builder /app/db/migration /app/db/migration

RUN mkdir -p /app/snapshots && chown -R vaultline:vaultline /app

USER vaultline

EXPOSE 8080 9090

ENTRYPOINT ["/usr/local/bin/vaultline"]