# The vhs image plus trowel built from this checkout, nats-server, the nats
# CLI, and the tools the tape types. docs/demo/record.sh builds and runs it.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X github.com/wyrd-company/trowel/internal/app.Version=demo" \
    -o /out/trowel ./cmd/trowel

FROM nats:2.15.3-alpine@sha256:558394a23dd3c36f2d3a64b51865fd09908010e80a542cea5e75c2af543ed62a AS nats
FROM natsio/nats-box:latest AS nats-box

FROM ghcr.io/charmbracelet/vhs:v2.0.0@sha256:7aeb3b71e4bb872e0177b6945a622c252ee9ced46b7a0007ede1b96c557799ca
# Keep APT on the image's Debian release when the stable alias moves.
RUN . /etc/os-release \
    && sed -i -e "s/^Suites: stable stable-updates$/Suites: ${VERSION_CODENAME} ${VERSION_CODENAME}-updates/" \
        -e "s/^Suites: stable-security$/Suites: ${VERSION_CODENAME}-security/" \
        /etc/apt/sources.list.d/debian.sources \
    && apt-get update \
    && apt-get install -y --no-install-recommends curl jq openssl \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/trowel /usr/local/bin/trowel
COPY --from=nats /usr/local/bin/nats-server /usr/local/bin/nats-server
COPY --from=nats-box /usr/local/bin/nats /usr/local/bin/nats
