# Build on the runner's native platform and cross-compile for the target, which
# is much faster than emulating the target architecture.
FROM --platform=$BUILDPLATFORM golang:1.27.5 AS builder

WORKDIR /app

# Download and verify dependencies first for better layer caching.
# go.sum is authoritative: dependencies are never re-resolved at build time.
COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .

ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w -X github.com/burnettdev/adsb2otel/pkg/otel/otlpconfig.ServiceVersion=${VERSION}" \
    -o app .

# Distroless static: CA certificates, tzdata and a nonroot user, with no shell,
# package manager or shared libraries. The binary is fully static, so it
# needs nothing else, and there are no unused OS packages to carry CVEs.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

WORKDIR /app

COPY --from=builder /app/app .

USER nonroot:nonroot

ENTRYPOINT ["./app"]
