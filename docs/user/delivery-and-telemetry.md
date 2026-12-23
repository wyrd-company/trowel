---
title: Delivery guarantees, dead letters, and telemetry
product: trowel
---

Trowel uses NATS JetStream as the durability boundary between webhook ingestion and outbound delivery, and carries W3C trace context across every hop. For operational procedures, see [Export telemetry and replay dead letters](monitor-and-handle-dead-letters.md). For metric names, status codes, and `Relay-*` headers, see [Command line, endpoints, and telemetry reference](reference/command-line-and-endpoints.md).

## Durable delivery and isolation

- **Acknowledgement before `202`:** Inbound webhooks answer `202 Accepted` only after JetStream persists and acknowledges the publish. Setting `message_id_header` copies the sender's delivery identifier into `Nats-Msg-Id` so JetStream deduplicates retries.
- **One durable consumer per destination:** Each `subjects[].destinations[]` entry gets its own durable consumer named `relay-<subject name>-<destination name>`. If one downstream HTTP endpoint or command fails, only that destination retries while sibling destinations continue uninterrupted.
- **Retry, backoff, and `ack_wait` interaction:** For HTTP destinations, Trowel's HTTP client follows redirects (using Go's default redirect policy, where `301`, `302`, and `303` switch `POST` to a bodyless `GET`) and evaluates the final response status; configure the final destination URL directly when the receiver requires the original HTTP method and request body. Any final HTTP response outside `2xx`, non-zero command exit, or timeout is treated as a failed delivery. While attempts remain below `max_deliver`, Trowel `NAK`s the message with the configured `backoff` delay (or immediately when `backoff` is omitted). On NATS JetStream, setting `backoff` on a consumer overrides `ack_wait` with the first `backoff` duration: for example, with `backoff: [1s, 5s, 30s, 2m]`, JetStream applies a 1-second acknowledgment wait on the first delivery even when `ack_wait` is `30s`. Choose a first `backoff` entry longer than normal destination execution time (or omit `backoff`) if slow HTTP endpoints or commands must not be redelivered while their first attempt is still running.
- **Dead-lettering (best effort):** When `max_deliver` is exhausted—or when a relay JSONata transform fails, because retrying a bad transform cannot succeed—Trowel attempts a best-effort publish of the original payload to `dlq_subject` with `Relay-*` failure headers, then terminates (`Term`) the message. If publishing to `dlq_subject` fails (for example, because the stream is full or unreachable), Trowel logs `dead-letter publish failed`, records `trowel.relay.dead_letters` with `trowel.outcome="failed"`, and still terminates the original message so a broken dead-letter subject cannot stall the consumer. If `dlq_subject` is unset, the failure is logged and the message is terminated.

## Trace propagation and central/satellite relays

Trowel installs W3C Trace Context and Baggage propagators so a single trace follows each event from HTTP ingress through JetStream to every destination:

- **Webhook boundary:** An external sender's `traceparent` header is recorded as a span link rather than the parent span, because webhook senders are typically outside your trust boundary. Webhook server spans omit query strings.
- **JetStream hop:** The producer span (`send <subject template>`) injects `traceparent` and `baggage` into NATS message headers. Each consumer worker extracts that context to start its `process <subject>` span, whether the consumer runs inside the same Trowel process or in a remote satellite Trowel instance subscribed to the same stream.
- **Outbound destinations:** HTTP destinations receive `traceparent` and `baggage` headers on the outbound request (`HTTP <method>` client span). Command destinations receive `TRACEPARENT`, `TRACESTATE`, and `BAGGAGE` environment variables, replacing any inherited or static `command.env` values.

When OpenTelemetry logs are configured, every JSON log record at or above `TROWEL_LOG_LEVEL` is exported alongside stderr output and carries `trace_id` and `span_id` for traced messages. On shutdown, Trowel waits up to 5 seconds to flush buffered spans, metrics, and logs.
