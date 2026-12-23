# The vhs image plus trowel built from this checkout, the Dev Container Feature
# launcher (/usr/local/bin/trowel-service), nats-server, the nats CLI, and the
# tools the tapes type. docs/demo/record.sh builds and runs it.
FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X github.com/wyrd-company/trowel/internal/app.Version=demo" \
    -o /out/trowel ./cmd/trowel

FROM nats:2.15.4-alpine@sha256:fa092d225d8f01cf6a2e8dd0cb51f2dc9457a4cabc47996c18eb1c0bd79aa523 AS nats
FROM natsio/nats-box:latest@sha256:5162fca0f56ebe6f78e612e1ded143ce978e088393476033020e6251358dba6f AS nats-box

FROM ghcr.io/charmbracelet/vhs:v2.0.1@sha256:fa3ee7d3a83ff04336b62cb9071ba81ad6a8ef3f55942d15b3d3cc40252b961c
# Keep APT on the image's Debian release when the stable alias moves.
RUN . /etc/os-release \
    && sed -i -e "s/^Suites: stable stable-updates$/Suites: ${VERSION_CODENAME} ${VERSION_CODENAME}-updates/" \
        -e "s/^Suites: stable-security$/Suites: ${VERSION_CODENAME}-security/" \
        /etc/apt/sources.list.d/debian.sources \
    && apt-get update \
    && apt-get install -y --no-install-recommends curl jq openssl \
    && rm -rf /var/lib/apt/lists/*
COPY --from=nats /usr/local/bin/nats-server /usr/local/bin/nats-server
COPY --from=nats-box /usr/local/bin/nats /usr/local/bin/nats
COPY features/src/trowel /tmp/trowel-feature
COPY --from=build /out/trowel /tmp/trowel-feature/ci-binary/trowel
# Install /usr/local/bin/trowel and the real /usr/local/bin/trowel-service
# launcher via the Dev Container Feature installer so captures exercise it.
RUN mkdir -p /command /etc/s6-overlay/s6-rc.d /etc/s6-overlay/user-bundles.d/user/contents.d \
    && touch /init /command/s6-rc \
    && SERVICEUSER=root bash /tmp/trowel-feature/install.sh \
    && rm -rf /tmp/trowel-feature
