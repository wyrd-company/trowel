---
title: Export telemetry and replay dead letters
product: trowel
---

Export OpenTelemetry traces, metrics, and logs from Trowel, correlate traces across central and satellite instances, and inspect or replay dead-lettered messages. For the complete list of `OTEL_*` variables, metric names, outcomes, and `Relay-*` headers, see [Command line, endpoints, and telemetry reference](reference/command-line-and-endpoints.md). For how traces and retries behave internally, see [Delivery guarantees, dead letters, and telemetry](delivery-and-telemetry.md).

![Inspecting a dead-lettered message in JetStream, fixing the downstream target, and replaying the decoded payload to the original subject](assets/dlq-replay.gif)

*The recording inspects a dead-lettered message on `dlq.orders` with `nats stream get --json`, fixes the downstream worker condition, decodes `.data` into a temporary file with `jq` and `base64 -d` before publishing only on success onto `orders.created`, and confirms the replayed payload reaches `ok.txt`.*

## Export OpenTelemetry signals

Trowel exports nothing until you configure an OTLP endpoint or signal exporter. Set the standard `OTEL_*` variables in the process environment before starting Trowel (they are read once at startup and are not reloaded on `SIGHUP`):

```bash
export OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318
export OTEL_RESOURCE_ATTRIBUTES=deployment.environment.name=production
trowel -config /etc/trowel/config.yml
```

Use an `https://` endpoint for TLS or an `http://` endpoint for plaintext; the URL scheme takes precedence over insecure settings. To export logs at a more detailed threshold, also set `TROWEL_LOG_LEVEL=debug`.

### Opt into optional HTTP metrics and attributes

Trowel records `go.*` runtime metrics and `otelhttp` HTTP request duration metrics by default. To also export HTTP body-size metrics and the `url.scheme` client attribute, set:

```bash
export OTEL_GO_X_HTTP_METRICS_OPTIN=http.client.request.body.size,http.server.request.body.size,http.server.response.body.size
export OTEL_GO_X_HTTP_METRIC_ATTRIBUTES_OPTIN=url.scheme
```

Group HTTP server metrics by `http.route` (HTTP server metrics omit `server.address` and `server.port`), and query `go.*` runtime metrics in dashboards and alerts.

## Correlate traces across central and satellite instances

When a central Trowel instance receives webhooks and satellite Trowel instances deliver messages to local targets:

1. Point every instance's `OTEL_EXPORTER_OTLP_ENDPOINT` at the same telemetry backend.
2. Give each satellite relay or destination a distinct `name` so each instance maintains its own durable JetStream consumer.
3. Verify in your trace viewer that each satellite's `process <subject>` span appears as a child of the central `send <subject template>` span within one trace.

## Inspect and replay dead letters

When a delivery exhausts `max_deliver` or a relay JSONata transform fails, Trowel attempts a best-effort publish of the original payload to `dlq_subject` with `Relay-*` metadata headers and then terminates the message (even if the dead-letter publish fails). Before replaying a dead-lettered message onto `Relay-Origin-Subject`, confirm both prerequisites:

- **Payload-only replay:** The command below republishes the raw message payload without the original inbound HTTP or NATS headers. Do not use this command as-is when a downstream transform or destination requires original headers.
- **All subscribers receive the replay:** Publishing onto `Relay-Origin-Subject` delivers the message to every durable consumer subscribed to that subject—including sibling destinations that already succeeded. Confirm sibling destinations are idempotent and safe to repeat before publishing.

1. Inspect dead-lettered messages with the `nats` CLI:

```bash
nats stream view <stream> --subject 'dlq.>'
```

Replace `<stream>` with the JetStream stream covering your `dlq_subject` (for example `EVENTS`). Check `Relay-Error`, `Relay-Destination`, `Relay-Attempts`, and `Relay-Origin-Subject` in the message headers, and note the dead-letter message's sequence number.

2. Fix the downstream failure or transform expression, then retrieve and decode the dead-letter payload into a temporary file before publishing it back onto `Relay-Origin-Subject`. Stopping on any non-zero exit guarantees error or usage text is never published to the live subject:

```bash
tmp_payload="$(mktemp)"
if msg_json="$(nats stream get <stream> <sequence> --json)" &&
   b64="$(printf '%s' "$msg_json" | jq -er '.data // ""')" &&
   printf '%s' "$b64" | base64 -d > "$tmp_payload"; then
  nats pub --no-templates --force-stdin <origin-subject> < "$tmp_payload"
fi
rm -f "$tmp_payload"
```

`--no-templates --force-stdin` sends the decoded bytes verbatim so payloads containing Go template syntax such as `{{ ... }}` are never expanded by the `nats` CLI. Replace `<origin-subject>`, `<stream>`, and `<sequence>` with the dead-letter message's `Relay-Origin-Subject`, stream name, and stream sequence number.

3. Verify the previously failing destination specifically succeeded in Trowel's stderr logs (`"msg":"delivered"` with `"destination":"<destination>"`) or in `trowel.relay.deliveries` filtered by `trowel.destination.name="<destination>"` and `trowel.outcome="delivered"`. Replace `<destination>` with the `Relay-Destination` header value from step 1.
