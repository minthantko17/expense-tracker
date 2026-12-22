# syntax=docker/dockerfile:1

# --- Build Stage ---
FROM golang:1.27-alpine AS build
WORKDIR /src

# download dependencies
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/api



# --- Run Stage ---
FROM alpine:3

RUN addgroup -S app && adduser -S -G app app
COPY --from=build /out/app /app
USER app

# the default port, real port is APP_PORT
EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:${APP_PORT:-8080}/health || exit 1

ENTRYPOINT ["/app"]
