FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/vaultline ./cmd/vaultline

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/vaultline /app/vaultline
COPY app.env /app/app.env
EXPOSE 8080 9090
ENTRYPOINT ["/app/vaultline"]
