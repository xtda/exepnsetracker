FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache build-base
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go run github.com/a-h/templ/cmd/templ@v0.3.1020 generate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dulce-control ./cmd/server \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dulce-admin ./cmd/admin

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && addgroup -S dulce && adduser -S -G dulce dulce
WORKDIR /app
COPY --from=build /out/dulce-control /usr/local/bin/dulce-control
COPY --from=build /out/dulce-admin /usr/local/bin/dulce-admin
RUN mkdir -p /app/data /app/backups && chown -R dulce:dulce /app
USER dulce
ENV APP_ADDRESS=:8080 DATABASE_PATH=/app/data/dulce-control.db BACKUP_DIR=/app/backups COOKIE_SECURE=true
EXPOSE 8080
VOLUME ["/app/data", "/app/backups"]
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 CMD wget -q -O - http://127.0.0.1:8080/health/ready || exit 1
ENTRYPOINT ["/usr/local/bin/dulce-control"]
