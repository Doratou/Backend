# Build the application with the Go version required by go.mod.
FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder --chown=app:app /out/app ./app
COPY --chown=app:app .env.example ./.env

RUN mkdir -p /app/logs && chown -R app:app /app/logs

USER app
EXPOSE 8080

ENTRYPOINT ["./app"]
