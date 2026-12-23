---
title: How Trowel works
product: trowel
---

Trowel bridges HTTP webhooks and NATS JetStream in both directions using a single Go binary and one YAML configuration file (plus optional `conf.d` snippets).

![A signed webhook is accepted, published to JetStream, and delivered to a command, while a forged one is rejected](assets/demo.gif)

*The recording demonstrates an end-to-end flow: Trowel validates its configuration, answers `200` on `/readyz`, accepts a signed webhook (`202`), transforms and delivers it to a command, and rejects a forged webhook (`401`) without publishing to JetStream.*

## Two directions, one process

- **Webhook to JetStream:** Trowel accepts `POST` requests on configured paths, verifies each request with HMAC, Ed25519, or a static token, optionally reshapes headers and payload with JSONata, expands a subject template, and returns `202 Accepted` only after JetStream acknowledges the publish.
- **JetStream to HTTP or command:** Trowel consumes JetStream subjects with one durable consumer per destination, optionally transforms each message, and delivers it either to an HTTP endpoint (with optional signing) or to a child process on stdin. Failed deliveries retry on the consumer's backoff schedule, then Trowel attempts a best-effort dead-letter publish and terminates the message when attempts run out.

Nothing in Trowel is specific to one webhook producer; GitHub webhooks are a common first integration, and [config.example.yml](examples/config.example.yml) illustrates them.

## Startup sequence

At startup Trowel proceeds in a fixed order so broken configuration or missing secrets fail fast before traffic is accepted:

1. Read the primary configuration file and any snippets in `conf.d`, expand `${NAME}` environment references, and validate the merged result.
2. Resolve every `*_vault` reference from OpenBao or Vault.
3. Connect to NATS.
4. Create or update one durable consumer per destination (`relay-<subject name>-<destination name>`) and start consuming.
5. Start the HTTP listener (serving webhooks, `/healthz`, and `/readyz`) and mark `/readyz` ready.

## What Trowel does not do

- **It does not create JetStream streams.** A stream must already cover every subject a webhook publishes to, every subject a relay consumes, and every `dlq_subject`.
- **It does not share one consumer across multiple destinations.** Each destination owns its own durable consumer so one failing endpoint never causes redelivery to healthy destinations.
- **It does not live-reload `server` settings or process environment variables.** Restart Trowel after changing `server`, environment variables referenced by `${NAME}`, or startup snapshots such as systemd `LoadCredential` or launcher-loaded env files. Everything else in the configuration—plus mutable `*_file` and `*_vault` secrets—reloads without restarting; see [How reload and snippets work](how-reload-and-snippets-work.md).

## Where it runs

| Target | Deployment method | Guide |
| --- | --- | --- |
| Linux host | APT, RPM, or AUR package with a `systemd` unit | [Install and run Trowel](install.md) |
| Container | `ghcr.io/wyrd-company/trowel` (`amd64` and `arm64`) | [Install and run Trowel](install.md#run-the-container-image) |
| Dev container | s6-overlay Feature (`ghcr.io/wyrd-company/trowel-features/trowel:0`) | [Run Trowel in a dev container](run-in-a-dev-container.md) |

## Next steps

- Walk through a complete working setup in [Relay your first webhook to a command](event-to-command-tutorial.md).
- Read [Secrets, signing, and redaction](secrets-signing-and-redaction.md) and [Delivery guarantees, dead letters, and telemetry](delivery-and-telemetry.md) for the security and delivery model.
- Look up exact fields, flags, and endpoints in [Configuration reference](reference/configuration-reference.md) and [Command line, endpoints, and telemetry reference](reference/command-line-and-endpoints.md).
