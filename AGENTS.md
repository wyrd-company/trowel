# Trowel

Trowel bridges HTTP webhooks and NATS JetStream. It accepts webhooks into JetStream and delivers JetStream messages to HTTP or command destinations.

## Why this exists

- Trowel separates webhook intake from delivery, using NATS JetStream as a buffer. Teams can accept webhooks while consumers are offline and route the same events to multiple HTTP endpoints or local commands without writing a separate integration for each destination.

## Outcomes

- A webhook is acknowledged as accepted only after JetStream confirms the publish.
- Each configured destination has independent delivery and retries. When retries are exhausted, Trowel attempts to publish the event to its configured dead-letter subject.
- Operators can reload configuration and rotate file- or Vault-backed secrets while the service runs. A rejected reload leaves the last working configuration active.

## Glossary

- [Webhook](docs/terms/webhook.yml) — an incoming HTTP POST that Trowel publishes to JetStream, with verification when configured.
- [Relay](docs/terms/relay.yml) — a configured subscription that delivers messages to its destinations.
- [Destination](docs/terms/destination.yml) — an HTTP endpoint or local command with its own durable consumer.
- [Dead-letter subject](docs/terms/dead-letter-subject.yml) — where Trowel attempts to publish messages after a permanent failure or when delivery attempts run out.
- [Snippet](docs/terms/snippet.yml) — a YAML file that adds webhooks and relays to the main configuration.

## Orient

```tree
.
├── cmd/trowel/         # CLI entry point
├── internal/
│   ├── app/            # Runtime wiring and reload lifecycle
│   ├── docgen/         # Source for generated reference pages
│   └── docscheck/      # Checks published pages, links and examples
├── features/          # Dev Container Feature and its installation tests
├── packaging/         # systemd package files and lifecycle scripts
└── .intentional/      # Release units and version projections
```

- Run `task check` for the CI workflow checks and `task docs:generate` to refresh generated reference pages and the published copy of the example. See [CONTRIBUTING.md](CONTRIBUTING.md) for setup, focused checks, and Trowel's release procedures.
- The release workflow writes [CHANGELOG.md](CHANGELOG.md) and [docs/user/CHANGELOG.md](docs/user/CHANGELOG.md). Use the release procedures in [CONTRIBUTING.md](CONTRIBUTING.md) to record a change. Apply the release-chain template recorded in [.toha.json](.toha.json) when changing its rendered workflows and actions.
