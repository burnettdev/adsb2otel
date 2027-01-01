FROM golang:1.27.5 AS builder

WORKDIR /app

# Download and verify dependencies first for better layer caching.
# go.sum is authoritative: dependencies are never re-resolved at build time.
COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .

ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/burnettdev/adsb2otel/pkg/otel/otlpconfig.ServiceVersion=${VERSION}" \
    -o app .

FROM debian:13.8-slim

# ca-certificates for TLS to OTLP backends
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 10001 --no-create-home --shell /usr/sbin/nologin adsb2otel

WORKDIR /app

COPY --from=builder /app/app .

USER 10001:10001

ENTRYPOINT ["./app"]
