[![CI](https://github.com/wyrd-company/trowel/actions/workflows/ci.yml/badge.svg)](https://github.com/wyrd-company/trowel/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/wyrd-company/trowel?filter=%5B0-9%5D*)](https://github.com/wyrd-company/trowel/releases) [![Documentation](https://img.shields.io/badge/docs-wyrd.foo-blue)](https://wyrd.foo/docs/trowel)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/user/assets/icon-dark.svg">
  <img src="docs/user/assets/icon-light.svg" alt="Trowel icon" width="120">
</picture>

# Trowel

Bidirectional NATS.io to webhook relay service

Connect webhook producers to JetStream and deliver events to HTTP endpoints or commands with configuration.

![A signed webhook is published to JetStream and delivered to a command. The relay rejects a webhook with an invalid signature.](docs/user/assets/demo.gif)

## Features

- Verify incoming webhooks, reshape headers and payloads with JSONata, and acknowledge requests after JetStream confirms the publish.
- Deliver JetStream messages to an HTTP endpoint or a command, with independent retries and dead-letter handling for each destination.
- Reload configuration snippets and rotate secrets from files, OpenBao, or Vault while the service runs.
- Follow a webhook through the relay with OpenTelemetry traces, metrics, and logs.

## Install

Trowel publishes Linux builds for amd64 and arm64. For registry setup and service configuration, see the [installation guide](https://wyrd.foo/docs/trowel/install).

### System packages

Add the Wyrd package repository using the [APT setup instructions](https://wyrd.foo/docs/trowel/install/#install-with-apt) or [RPM setup instructions](https://wyrd.foo/docs/trowel/install/#install-with-rpm). On Arch Linux, use an AUR helper such as `paru`.

```sh
sudo apt install trowel
```

```sh
sudo dnf install trowel
```

```sh
paru -S trowel-bin
```

### Container image

```sh
docker pull ghcr.io/wyrd-company/trowel:latest
```

### Release archive

Pick a numeric Trowel code release tag from [GitHub Releases](https://github.com/wyrd-company/trowel/releases). The example uses `0.4.1`. Run these commands in an empty directory.

```sh
version=0.4.1
archive="trowel_${version}_linux_$(uname -m).tar.gz"
base="https://github.com/wyrd-company/trowel/releases/download/$version"
curl --fail --location --remote-name "$base/$archive"
curl --fail --location --remote-name "$base/checksums.txt"
sha256sum --check --ignore-missing checksums.txt
tar -xzf "$archive" trowel config.example.yml
sudo install -m 0755 trowel /usr/local/bin/trowel
```

### Dev Container Feature

Add the Feature to your project's `devcontainer.json` with an s6-overlay 3 base image and `/init` as PID 1. See [Run Trowel in a dev container](https://wyrd.foo/docs/trowel/run-in-a-dev-container) for configuration and setup.

```json
{
  "image": "ghcr.io/wyrd-company/devcontainers/base:noble",
  "overrideCommand": false,
  "features": {
    "ghcr.io/wyrd-company/trowel-features/trowel:0": {}
  }
}
```

```sh
devcontainer up --workspace-folder .
```

## Prerequisites

For standalone installations, Trowel needs a reachable NATS server with JetStream enabled and a stream covering the configured subjects. The example Docker Compose stack provisions both.

## Quickstart

Use Git, curl, and Docker with Compose to start Trowel with the example configuration and check that it is ready.

```sh
git clone https://github.com/wyrd-company/trowel.git
cd trowel
docker compose up --build --wait
curl --fail --silent --show-error http://localhost:8080/readyz
```

The endpoint returns `ready`. Run `docker compose down` to stop the stack. Follow the [event-to-command tutorial](https://wyrd.foo/docs/trowel/event-to-command-tutorial) to send a signed webhook and see a command receive it.

## Credits

- [NATS JetStream](https://docs.nats.io/nats-concepts/jetstream) stores events and tracks delivery.
- [JSONata](https://jsonata.org/) transforms messages through [jsonata-go](https://github.com/blues/jsonata-go).
- [OpenTelemetry](https://opentelemetry.io/) provides tracing, metrics, and logs.
