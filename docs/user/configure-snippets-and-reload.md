---
title: Manage configuration snippets and hot reload
product: trowel
---

Use `conf.d` snippets to add webhooks and subject relays without editing the main configuration file, and trigger reloads safely without dropping in-flight deliveries. For the underlying merge rules and atomic generation switch, see [How reload and snippets work](how-reload-and-snippets-work.md). For every YAML field, see [Configuration reference](reference/configuration-reference.md).

![Adding a conf.d snippet triggers an automatic reload and enables the new webhook route without restarting Trowel](assets/reload.gif)

*The recording starts with Trowel running `tutorial-trowel.yml` with `DEPLOY_TOKEN` exported and `/tmp/trowel-tutorial` created: `POST /hooks/deploy` returns `404 Not Found`. Copying `tutorial-snippet.yml` into `conf.d/10-deploy.yml` causes `trowel -validate` to report `snippets: 1`, Trowel logs `"config reloaded"`, and `POST /hooks/deploy` then answers `202 Accepted` and appends the delivery to `deliveries.txt`.*

## Prerequisites

- A running Trowel process configured with a primary YAML file (such as `/etc/trowel/config.yml` or `/config/config.yml`).
- Any NATS JetStream subjects referenced by the new snippet must already be covered by an existing stream (for the example below, `orders.>` and `dlq.>`).
- Any `${NAME}` environment variables referenced by the snippet must be set in both your validation shell and the running Trowel service environment. Because `${NAME}` reads the environment Trowel started with, if you introduce a new variable (such as `DEPLOY_TOKEN` in the example below) into `/etc/trowel/trowel.env` or your container environment, restart Trowel after setting it—or use `secret_file` / `secret_vault` instead so no restart is needed.
- Any output path written by a `command` destination must exist and be writable by Trowel's user. The packaged `trowel.service` systemd unit sets `PrivateTmp=yes`, `DynamicUser=yes`, and `ProtectSystem=strict`, so a `/tmp/...` directory created in your host shell is invisible inside that service. For the packaged systemd unit, write to a service-owned state directory such as `/var/lib/trowel/deliveries.txt` by adding `StateDirectory=trowel` in `sudo systemctl edit trowel` (followed by `sudo systemctl restart trowel`), or override `ReadWritePaths`. For local or container runs without `PrivateTmp`, `mkdir -p /tmp/trowel-tutorial` matches [tutorial-snippet.yml](examples/tutorial-snippet.yml) directly.

## 1. Write a snippet in `conf.d`

Create a `.yml` or `.yaml` file (without a leading `.`) inside the `conf.d` directory beside your primary configuration file. Prefix filenames with numbers such as `10-deploy.yml` to make lexical load order explicit. The packaged systemd example below writes to `/var/lib/trowel/deliveries.txt` (backed by `StateDirectory=trowel`); for local or container testing you can also download [tutorial-snippet.yml](examples/tutorial-snippet.yml):

```yaml
# /etc/trowel/conf.d/10-deploy.yml
webhooks:
  - path: /hooks/deploy
    subject: orders.deploy
    verify:
      static:
        header: X-Deploy-Token
        secret: ${DEPLOY_TOKEN}

subjects:
  - name: deploy-log
    subject: orders.deploy
    consumer:
      deliver_policy: new
      max_deliver: 3
      dlq_subject: dlq.orders
    destinations:
      - name: logger
        command:
          argv: ["sh", "-c", "echo \"$RELAY_SUBJECT $(cat)\" >> /var/lib/trowel/deliveries.txt"]
```

Do not repeat `server`, `nats`, or `vault` in a snippet if another file already defines them, and do not reuse an existing webhook `path` or relay `name`.

## 2. Validate the combined configuration

Export any `${NAME}` variables referenced by your primary config and snippets in your shell, then run `-validate` against the primary configuration file to verify the merged files without connecting to NATS or OpenBao:

```bash
export DEPLOY_TOKEN=<deploy-token>
trowel -config /etc/trowel/config.yml -validate
```

Replace `<deploy-token>` with your shared token value. Confirm the JSON output logs `"msg":"config valid"` with the expected `snippets`, `webhooks`, and `subjects` counts and exits `0`.

## 3. Apply the change by file watch or `SIGHUP`

- **Automatic reload on file change:** After writing, updating, or deleting a snippet in `conf.d`, Trowel waits 500ms for the watched directories to go quiet and reloads automatically.
- **Explicit reload (required after rotating mutable `*_file` or `*_vault` secrets, or editing a symlink target outside `conf.d`):** Send `SIGHUP` to the process:

```bash
# On a systemd host
sudo systemctl reload trowel

# In a dev container using s6-overlay
sudo /command/s6-svc -h /run/service/trowel

# Direct process signal
kill -HUP <trowel-pid>
```

Here `<trowel-pid>` is the PID of the running `trowel` process.

## 4. Verify the reload succeeded

Inspect Trowel's stderr logs (or systemd journal) for `"config reloaded"`:

```bash
journalctl -u trowel -n 20 --no-pager | grep -E 'config reloaded|config reload failed'
```

A successful reload logs `"msg":"config reloaded"` along with the number of loaded snippets. If validation, secret resolution, or consumer preparation fails, Trowel logs `"msg":"config reload failed; keeping current configuration"` with the error reason and keeps serving the previous configuration unchanged.

## 5. Restart when required and clean up removed consumers

Changes to the `server` section or to process environment variables referenced by `${NAME}` require a full restart (`sudo systemctl restart trowel`) rather than a reload. When you remove a relay or destination from a snippet, its JetStream durable consumer (`relay-<relay>-<destination>`) remains on the NATS server; remove it explicitly if you no longer need its state:

```bash
nats consumer rm <stream> relay-<relay>-<destination>
```

Replace `<stream>`, `<relay>`, and `<destination>` with the JetStream stream name, `subjects[].name`, and `destinations[].name`.
