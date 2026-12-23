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

Feature tests need Docker and the [devcontainer CLI](https://github.com/devcontainers/cli): `task feature:test` and `task feature:runtime` install a binary built from the checkout. The Ansible Feature is not published yet, so `task feature:test` copies the Feature to `.tmp/feature-test` without `installsAfter` entries that do not resolve, and an `ansible-setup` fixture in `features/test/trowel/trowel-ansible-setup/` stands in for it.

`task demo` records the documentation captures in `docs/user/assets/` (`demo.gif`, `reload.gif`, `secrets-rotation.gif`, `dlq-replay.gif`, `install-and-start.gif`, `devcontainer-service.gif`, and `validate-ready.png`) from the tapes under [`docs/demo/`](docs/demo) with vhs in Docker. `task docs:generate` regenerates `docs/user/reference/` and `docs/user/examples/config.example.yml`, and `task docs:check` checks generated drift, links, examples, and asset usage.

## Releases

[Intentional](https://wyrd.foo/docs/intentional) is the only version and release mechanism. Record a user-visible change with `intentional add`, and release with `intentional plan`, `apply`, and `tag`. `apply` writes `CHANGELOG.md` and the Feature version. Tags are bare SemVer values such as `0.1.0`.

The docs unit can tag the same commit (`trowel-docs@<version>`), so the Release workflow builds the release tag by name. To rebuild a release, run Release by hand with the `tag` input; then run Publish to wyrd.foo with that tag as `ref`, because only tag-push release runs trigger docs publishing.

Pushing a release tag:

1. Proves the pinned [repo.wyrd.foo](https://github.com/wyrd-company/repo.wyrd.foo) publisher contract, then creates the GitHub release with archives, DEB and RPM packages, `checksums.txt`, and notes from `CHANGELOG.md`.
2. Publishes the multi-arch image as `:<version>`, `:<major>.<minor>`, and `:latest`. Nothing publishes from `main` alone.
3. After the release succeeds, submits the release manifest to repo.wyrd.foo, publishes the product and `docs/user/` to wyrd.foo through the wyrd.foo v2 reusable workflow, and publishes the devcontainer Feature.

`REPO_WYRD_FOO_PUBLISHER_COMMIT` in `.github/workflows/release.yml` pins the repo.wyrd.foo commit whose publisher contract and `config/products.json` each release is checked against. Move it when repo.wyrd.foo changes that contract or trowel's allowlist entry.

Publishing uses these repository or organization secrets:

- `REPO_WYRD_FOO_PUBLISHER_APP_ID`
- `REPO_WYRD_FOO_PUBLISHER_PRIVATE_KEY`
- `WYRD_TOOLS_DOCS_PUBLISHER_APP_ID`
- `WYRD_TOOLS_DOCS_PUBLISHER_PRIVATE_KEY`

Pushing a docs tag, `trowel-docs@<version>`, publishes the docs alone. A docs-only fix is a `trowel-docs` intent: it releases the docs unit on its own. A push to `main` does not publish docs.

Recover a failed step by dispatching Submit package release, Publish to wyrd.foo (with the tag or commit as `ref`), or Publish devcontainer Feature with the release tag.
