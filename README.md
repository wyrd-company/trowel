<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/user/assets/icon-dark.svg">
    <img src="docs/user/assets/icon-light.svg" alt="Trowel icon" width="160">
  </picture>
</p>

# Trowel

A small Go service that bridges HTTP webhooks and NATS JetStream in both directions. Documentation lives at [wyrd.foo/docs/trowel](https://wyrd.foo/docs/trowel), published from [`docs/user/`](docs/user).

- **Webhook → NATS**: accepts `POST` requests on configured paths, verifies them, optionally transforms headers and payload with JSONata, expands a subject template, and publishes to JetStream with a stream acknowledgement.
- **NATS → HTTP or command**: consumes JetStream subjects with a durable consumer per destination, optionally transforms, then delivers to an HTTP endpoint (with optional signing) or to a child process. Failed deliveries retry per the consumer settings and dead-letter to a subject when attempts run out.

The first intended producer is GitHub webhooks, but nothing is GitHub-specific.

## Run

```sh
cp config.example.yml config.yml     # edit paths, subjects, secrets
export NATS_URL=nats://localhost:4222 GITHUB_WEBHOOK_SECRET=...
go run ./cmd/trowel -config config.yml -validate
go run ./cmd/trowel -config config.yml
```

With Docker Compose, which starts a JetStream-enabled NATS server alongside the relay:

```sh
GITHUB_WEBHOOK_SECRET=... docker compose up --build
```

Flags and environment:

| Flag / variable | Purpose | Default |
| --- | --- | --- |
| `-config`, `TROWEL_CONFIG` | Path to the YAML config | `config.yml` |
| `-validate` | Load and validate the config, then exit | |
| `TROWEL_LOG_LEVEL` | `debug`, `info`, `warn`, `error` | `info` |
| `OTEL_*` | OpenTelemetry traces, metrics, and logs, such as `OTEL_EXPORTER_OTLP_ENDPOINT`. See [`docs/user/monitor-and-handle-dead-letters.md`](docs/user/monitor-and-handle-dead-letters.md). | nothing exported |

Snippets in a `conf.d` directory beside the config, such as `/etc/trowel/conf.d`, add webhooks and relays without editing it; see [`docs/user/configure-snippets-and-reload.md`](docs/user/configure-snippets-and-reload.md). Trowel reloads the config when the file or a snippet changes and on `SIGHUP`, and keeps the running config when the new one fails. See [`docs/user/how-reload-and-snippets-work.md`](docs/user/how-reload-and-snippets-work.md).

Endpoints: `/healthz` (process up), `/readyz` (startup/shutdown lifecycle flag: `200` after initial startup finishes, does not flip on rejected reloads or later NATS disconnects), plus every configured webhook path. Health is served on the same listener. See [`docs/user/reference/command-line-and-endpoints.md`](docs/user/reference/command-line-and-endpoints.md).

Secrets can be inline, read from files, or read from OpenBao or Vault over https or a unix socket at startup and on reload. See [`docs/user/configure-secrets.md`](docs/user/configure-secrets.md), [`docs/user/reference/configuration-reference.md`](docs/user/reference/configuration-reference.md), and the annotated [`config.example.yml`](config.example.yml).

## Install

- APT, RPM, and AUR (`trowel-bin`) packages from [repo.wyrd.foo](https://repo.wyrd.foo), with a systemd unit. See [`docs/user/install.md`](docs/user/install.md).
- Container image `ghcr.io/wyrd-company/trowel`.
- Release archives and checksums on [GitHub releases](https://github.com/wyrd-company/trowel/releases).
- Devcontainer Feature `ghcr.io/wyrd-company/trowel-features/trowel`, which runs Trowel under s6-overlay. See [`docs/user/run-in-a-dev-container.md`](docs/user/run-in-a-dev-container.md). Its source is [`features/`](features).

## Development

Needs Go and [Task](https://taskfile.dev).

```sh
task test      # go test ./...
task check     # vet, format, build, GoReleaser, scripts, workflows, intentional, tests
task build     # bin/trowel
task validate CONFIG=config.yml
```

The end-to-end test starts an embedded NATS server. The OpenBao tests run a real `bao server -dev` and skip without one; set `TROWEL_BAO` to the binary or put `bao` on `PATH`. `task ci` fails when they skip.

Feature tests need Docker and the [devcontainer CLI](https://github.com/devcontainers/cli): `task feature:test` and `task feature:runtime` install a binary built from the checkout. `task feature:root-isolation` checks that the service user cannot influence what the s6 service does as root. The Ansible Feature is not published yet, so `task feature:test` copies the Feature to `.tmp/feature-test` without `installsAfter` entries that do not resolve, and an `ansible-setup` fixture in `features/test/trowel/trowel-ansible-setup/` stands in for it.

`task demo` records the documentation captures in `docs/user/assets/` (`demo.gif`, `reload.gif`, `secrets-rotation.gif`, `dlq-replay.gif`, `install-and-start.gif`, `devcontainer-service.gif`, and `validate-ready.png`) from the tapes under [`docs/demo/`](docs/demo) with vhs in Docker. `task docs:generate` regenerates `docs/user/reference/` and `docs/user/examples/config.example.yml`, and `task docs:check` checks generated drift, links, examples, and asset usage.

## Releases

Record a user-visible change with [Intentional](https://intentional.foo/) using `intentional add`. After CI succeeds on the default branch, [Intentional Release](https://intentional.foo/docs/release/release-chain/) applies pending intents, writes the changelog and version projections, and tags the release. The chain stages and smoke tests its assets before publishing.

A Trowel release publishes GoReleaser archives, DEB and RPM packages, `checksums.txt`, and `release-manifest.json` on GitHub. It also publishes the multi-platform image at `ghcr.io/wyrd-company/trowel` and the Dev Container Feature at `ghcr.io/wyrd-company/trowel-features/trowel`. The package hook submits the build's retained manifest to [repo.wyrd.foo](https://github.com/wyrd-company/repo.wyrd.foo). The docs hook publishes the release and `docs/user/` to wyrd.foo once the three targets are public.

`REPO_WYRD_FOO_PUBLISHER_COMMIT` in the [release build action](.github/actions/build-release/action.yml) pins the publisher contract and its Trowel allowlist entry. Update the build pin and the [submission action pin](.github/workflows/submit-package.yml) together when updating that contract.

Publishing uses these repository or organization secrets:

- `REPO_WYRD_FOO_PUBLISHER_APP_ID`
- `REPO_WYRD_FOO_PUBLISHER_PRIVATE_KEY`
- `WYRD_TOOLS_DOCS_PUBLISHER_APP_ID`
- `WYRD_TOOLS_DOCS_PUBLISHER_PRIVATE_KEY`

Record docs-only changes as `trowel-docs` intents. The docs-only hook publishes those releases to wyrd.foo, and the code hook publishes the docs when both units release together.

Retry failed jobs in the original Release run to reuse its staged assets and package handoff. Use [Publish docs](.github/workflows/publish-docs.yml) with a tag or commit as `ref` to publish documentation manually.
