FROM golang:alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -a -installsuffix cgo -o sqld cmd/server/main.go cmd/server/handlers.go cmd/server/web_handlers.go
RUN go build -o sqld-cli cmd/cli/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates sqlite curl
WORKDIR /root/

COPY --from=builder /app/sqld .
COPY --from=builder /app/sqld-cli .
COPY --from=builder /app/config.yaml .
COPY --from=builder /app/web ./web

RUN mkdir -p data

EXPOSE 8080 8081 9090

CMD ["./sqld"]