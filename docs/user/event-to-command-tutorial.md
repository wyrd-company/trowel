---
title: Relay your first webhook to a command
product: trowel
---

In this tutorial we start a local JetStream-enabled NATS server and Trowel, send a signed webhook, observe the transformed payload delivered to a local command, verify that a forged signature is rejected, and add a hot-reloaded `conf.d` snippet without restarting Trowel.

![A signed webhook is accepted, published to JetStream, and delivered to a command, while a forged one is rejected](assets/demo.gif)

*The recording shows `trowel -validate` succeeding, Trowel starting and answering `200` on `/readyz`, a signed `POST /hooks/orders` request returning `202 Accepted` and writing the transformed order payload to `deliveries.txt`, and a forged signature returning `401 Unauthorized` without adding a message to the stream.*

## Prerequisites

We need `trowel`, `nats-server`, the `nats` CLI, `curl`, `openssl`, and `jq` installed locally. See [Install and run Trowel](install.md) if `trowel` is not yet on your `PATH`.

## 1. Create a working directory and start JetStream

First we create a clean working directory, start a local JetStream server, and create the `ORDERS` stream covering `orders.>` and `dlq.>`. Trowel never creates streams on its own, so the stream must exist first (see [How Trowel works](overview.md#what-trowel-does-not-do)).

```bash
mkdir -p /tmp/trowel-tutorial/conf.d
nats-server --jetstream --store_dir /tmp/trowel-tutorial/js >/tmp/trowel-tutorial/nats.log 2>&1 &
NATS_PID=$!
sleep 1
nats stream add ORDERS --subjects 'orders.>,dlq.>' --defaults
```

The last command prints the `ORDERS` stream summary with `Subjects: orders.>, dlq.>` and `Messages: 0`.

## 2. Download and validate the tutorial configuration

Now we save [tutorial-trowel.yml](examples/tutorial-trowel.yml) as `/tmp/trowel-tutorial/config.yml`, export the shared webhook secret, and validate the file before starting Trowel.

```bash
export ORDERS_SECRET=sample-orders-secret
export DEPLOY_TOKEN=sample-deploy-token
trowel -config /tmp/trowel-tutorial/config.yml -validate
```

Trowel writes a JSON log line confirming the configuration is valid and exits `0`:

```json
{"level":"INFO","msg":"config valid","path":"/tmp/trowel-tutorial/config.yml","snippets":0,"webhooks":1,"subjects":1}
```

## 3. Start Trowel and verify readiness

Now we start Trowel in the background and check `/readyz`.

```bash
trowel -config /tmp/trowel-tutorial/config.yml 2>/tmp/trowel-tutorial/trowel.log &
TROWEL_PID=$!
sleep 1
curl -si http://127.0.0.1:8080/readyz
```

`/readyz` answers `200 OK` with `ready`:

```text
HTTP/1.1 200 OK
...

ready
```

## 4. Send a signed webhook and observe command delivery

Now we build a sample JSON body, sign it with HMAC-SHA256 using `$ORDERS_SECRET`, and `POST` it to `/hooks/orders`. Trowel verifies the signature, publishes the message to `orders.created`, applies the JSONata payload transform, and delivers the transformed JSON to the `printer` command on stdin.

```bash
body='{"id":"A-1001","total":42,"note":"dropped by the transform"}'
sig=$(printf %s "$body" | openssl dgst -sha256 -hmac "$ORDERS_SECRET" -r | cut -d' ' -f1)
curl -si http://127.0.0.1:8080/hooks/orders \
  -H 'X-Event: created' \
  -H "X-Signature: sha256=$sig" \
  -d "$body" | head -n 1
```

Trowel answers `202 Accepted` once JetStream acknowledges the publish:

```text
HTTP/1.1 202 Accepted
```

Now wait briefly for the asynchronous command delivery to finish (because `202 Accepted` acknowledges the JetStream publish before the consumer invokes the command) and inspect `/tmp/trowel-tutorial/deliveries.txt`:

```bash
for _ in $(seq 1 20); do
  grep -q '^orders.created ' /tmp/trowel-tutorial/deliveries.txt 2>/dev/null && break
  sleep 0.25
done
cat /tmp/trowel-tutorial/deliveries.txt
```

We see the expanded subject followed by the transformed payload, with `note` removed:

```text
orders.created {"order":"A-1001","total":42}
```

## 5. Verify forged requests are rejected

Now we send the same payload with an invalid signature:

```bash
curl -si http://127.0.0.1:8080/hooks/orders \
  -H 'X-Event: created' \
  -H 'X-Signature: sha256=forged' \
  -d "$body" | head -n 1
```

Trowel rejects the request with `401 Unauthorized` before touching JetStream:

```text
HTTP/1.1 401 Unauthorized
```

Confirm the stream still holds only one message:

```bash
nats stream info ORDERS --json | jq .state.messages
```

```text
1
```

## 6. Add a `conf.d` snippet and verify hot reload

Now we add a second webhook and command relay without restarting Trowel. Download [tutorial-snippet.yml](examples/tutorial-snippet.yml) into `/tmp/trowel-tutorial/conf.d/10-deploy.yml`. Trowel watches `conf.d` beside the configuration file and reloads automatically after half a second of quiet (see [How reload and snippets work](how-reload-and-snippets-work.md)).

```bash
sleep 1
grep '"config reloaded"' /tmp/trowel-tutorial/trowel.log | tail -n 1 | jq -c '{msg, snippets}'
```

We see Trowel log the reload with one snippet loaded:

```json
{"msg":"config reloaded","snippets":1}
```

Now send a request to the newly added `/hooks/deploy` route, wait for the asynchronous command delivery, and check the delivery log:

```bash
curl -si http://127.0.0.1:8080/hooks/deploy \
  -H "X-Deploy-Token: $DEPLOY_TOKEN" \
  -d '{"release":"0.4.0"}' | head -n 1
for _ in $(seq 1 20); do
  grep -q '^orders.deploy ' /tmp/trowel-tutorial/deliveries.txt 2>/dev/null && break
  sleep 0.25
done
cat /tmp/trowel-tutorial/deliveries.txt
```

Trowel answers `HTTP/1.1 202 Accepted`, and `/tmp/trowel-tutorial/deliveries.txt` now contains both deliveries:

```text
orders.created {"order":"A-1001","total":42}
orders.deploy {"release":"0.4.0"}
```

## 7. Clean up

Stop the tutorial processes and remove the temporary directory:

```bash
kill "$TROWEL_PID" "$NATS_PID"
rm -rf /tmp/trowel-tutorial
```

## What we built and where to go next

We validated and started a local Trowel relay, verified HMAC-signed webhook ingestion and JSONata payload transformation into a command destination, confirmed forged requests return `401`, and hot-reloaded a `conf.d` snippet without restarting the process.

- Learn how to manage production snippets and `SIGHUP` reloads in [Manage configuration snippets and hot reload](configure-snippets-and-reload.md).
- Move secrets out of environment variables with [Configure secrets with files, OpenBao, or Vault](configure-secrets.md).
- Look up every configuration field and HTTP status code in [Configuration reference](reference/configuration-reference.md) and [Command line, endpoints, and telemetry reference](reference/command-line-and-endpoints.md).
