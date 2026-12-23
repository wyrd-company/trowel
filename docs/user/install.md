---
title: Install and run Trowel
product: trowel
install: true
---

Install Trowel on Linux (`amd64` or `arm64`) as a system package, container image, or release archive, then validate your configuration and start the service. For every configuration field, see [Configuration reference](reference/configuration-reference.md).

![Installing a configuration file, validating it with trowel -validate, starting Trowel, and verifying /healthz and /readyz](assets/install-and-start.gif)

*The animated recording walks through copying `config.example.yml` to a working configuration, validating it with `trowel -validate`, starting Trowel, and confirming `GET /healthz` and `GET /readyz` return `200 OK`.*

![Final terminal output of trowel -validate, /healthz, and /readyz returning 200](assets/validate-ready.png)

*The still terminal capture shows the settled `config valid`, `200 OK ok`, and `200 OK ready` responses.*

## Install with APT

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://repo.wyrd.foo/pubkey.gpg |
  sudo tee /etc/apt/keyrings/wyrd-company.gpg >/dev/null
echo "deb [signed-by=/etc/apt/keyrings/wyrd-company.gpg] \
https://repo.wyrd.foo/apt stable main" |
  sudo tee /etc/apt/sources.list.d/wyrd-company.list >/dev/null
sudo apt update
sudo apt install trowel
```

## Install with RPM

```bash
sudo curl -fsSL https://repo.wyrd.foo/wyrd.repo \
  -o /etc/yum.repos.d/wyrd.repo
sudo dnf install trowel
```

## Install from the Arch User Repository

```bash
paru -S trowel-bin
```

## Configure and start the systemd service

Linux packages install `/usr/bin/trowel`, a `trowel.service` systemd unit, an empty `/etc/trowel/conf.d` directory, and an annotated example at `/usr/share/doc/trowel/config.example.yml` (also downloadable as [config.example.yml](examples/config.example.yml)). A fresh installation stays stopped until you write `/etc/trowel/config.yml` and enable the unit. Before starting Trowel, make sure a JetStream stream already covers every subject your configuration publishes to, consumes, or dead-letters (for the annotated example, a stream covering `github.>` and `dlq.>`).

1. Copy the annotated example and edit it for your NATS server, webhooks, and relays:

```bash
sudo install -d -m 0755 /etc/trowel
sudo cp /usr/share/doc/trowel/config.example.yml /etc/trowel/config.yml
sudoedit /etc/trowel/config.yml
```

2. Supply every `${NAME}` variable referenced by `/etc/trowel/config.yml` in `/etc/trowel/trowel.env` (mode `0600`), then load it into your shell when running `-validate` (because `trowel -validate` runs outside the systemd unit that reads `trowel.env`):

```bash
sudo tee /etc/trowel/trowel.env >/dev/null <<'EOF'
NATS_URL=nats://127.0.0.1:4222
GITHUB_WEBHOOK_SECRET=<github-webhook-secret>
DEPLOY_HMAC_SECRET=<deploy-hmac-secret>
EOF
sudo chmod 0600 /etc/trowel/trowel.env
sudo bash -c 'set -a; . /etc/trowel/trowel.env; set +a; trowel -config /etc/trowel/config.yml -validate'
sudo systemctl enable --now trowel
```

Replace `<github-webhook-secret>` and `<deploy-hmac-secret>` with your shared secrets (or adjust the variables to match your edited `config.yml`).

3. Verify the service is active and initial startup completed:

```bash
systemctl status trowel --no-pager
curl -sf http://127.0.0.1:8080/readyz
```

`ready` confirms Trowel completed initial startup (connected to NATS and started all initial consumers). Note that `/readyz` is a startup/shutdown lifecycle flag and does not flip on rejected reloads or later NATS disconnects; monitor Trowel logs and metrics for ongoing health.

### Provide secrets and permissions to the systemd unit

The unit reads optional `NAME=value` lines from `/etc/trowel/trowel.env` (keep it mode `0600`) so `${NAME}` references stay out of `config.yml`. Because the unit runs as a systemd `DynamicUser` with a read-only view of the filesystem, supply secret files with systemd credentials so the service reads them from `$CREDENTIALS_DIRECTORY`:

```ini
# sudo systemctl edit trowel
[Service]
LoadCredential=github-webhook:/etc/trowel/github-webhook
Environment=GITHUB_WEBHOOK_SECRET_FILE=%d/github-webhook
```

```yaml
secret_file: ${GITHUB_WEBHOOK_SECRET_FILE}
```

Systemd snapshots `LoadCredential` files when the service starts, so rotate those credentials with `sudo systemctl restart trowel` rather than `reload`. When a `command` destination needs a fixed account or write access, override the unit:

```ini
[Service]
DynamicUser=no
User=deploy
ReadWritePaths=/srv/deploy
```

Add independent webhooks and relays as files in `/etc/trowel/conf.d` rather than editing `config.yml`; see [Manage configuration snippets and hot reload](configure-snippets-and-reload.md). Package upgrades restart a running relay on the new binary, and package removal leaves `/etc/trowel` in place.

## Run the container image

The multi-architecture (`amd64` and `arm64`) container image runs as an unprivileged `trowel` user, reads `/config/config.yml` and any snippets in `/config/conf.d`, and defines a health check on `/readyz`. Before starting the container, ensure a JetStream stream covers every subject your configuration publishes to, consumes, or dead-letters (for [config.example.yml](examples/config.example.yml), `github.>` and `dlq.>`).

1. Create a host directory with `config.yml` and `conf.d/` (keeping `server.listen: ":8080"` so the published port reaches Trowel inside the container) and prepare an env file containing every `${NAME}` variable referenced by `config.yml`:

```bash
mkdir -p "$PWD/trowel/conf.d"
cp config.example.yml "$PWD/trowel/config.yml"
chmod 0644 "$PWD/trowel/config.yml"
cat > "$PWD/trowel.env" <<'EOF'
NATS_URL=nats://nats.example.internal:4222
GITHUB_WEBHOOK_SECRET=<github-webhook-secret>
DEPLOY_HMAC_SECRET=<deploy-hmac-secret>
EOF
chmod 0600 "$PWD/trowel.env"
```

Replace `<github-webhook-secret>`, `<deploy-hmac-secret>`, and `NATS_URL` with values for your environment (or adjust the variables to match your edited `config.yml`).

2. Validate the configuration and start the container, mounting the directory over `/config` so file replacements trigger hot reloads:

```bash
docker run --rm \
  -v "$PWD/trowel:/config:ro" \
  --env-file "$PWD/trowel.env" \
  ghcr.io/wyrd-company/trowel:latest -config /config/config.yml -validate

docker run -d --name trowel \
  -p 127.0.0.1:8080:8080 \
  -v "$PWD/trowel:/config:ro" \
  --env-file "$PWD/trowel.env" \
  ghcr.io/wyrd-company/trowel:latest
```

3. Verify the container reaches `healthy`:

```bash
docker inspect --format '{{.State.Health.Status}}' trowel
```

### Run the example Docker Compose stack

The repository's `docker-compose.yml` starts a JetStream-enabled NATS server, initializes the `EVENTS` stream, and runs Trowel:

```bash
GITHUB_WEBHOOK_SECRET=change-me docker compose up --build
```

### Upgrade the Compose NATS server

Before upgrading an existing Compose stack from NATS 2.11 to 2.15, stop Trowel and NATS and take a cold backup of the `nats-data` volume. Record the exact NATS image and keep the Compose configuration the stack was running. Test the upgrade on a copy of the volume first. Compare the `EVENTS` stream's message count and its durable consumers' acknowledgment positions, and check the NATS logs for consumers whose state was reset or removed. If Trowel recreates a missing durable, `deliver_policy` controls where delivery resumes.

To roll back, stop Trowel and NATS, restore the cold backup into a clean volume, and start the recorded 2.11 image with its pre-upgrade configuration. The backup restores messages and acknowledgments to the point before the upgrade; keep the upgraded volume to recover any messages written after the backup. Upstream upgrade notes cover other configurations and version pairs: [NATS 2.12](https://docs.nats.io/release-notes/upgrade-to-2.12), [NATS 2.14](https://docs.nats.io/release-notes/upgrade-to-2.14), and [NATS 2.15](https://docs.nats.io/release-notes/upgrade-to-2.15).

The Compose server keeps the unlimited default for consumers per stream, and stream initialization preserves the settings of an existing `EVENTS` stream. If you manage your own NATS server, check its server, account, and stream limits before adding relay destinations: Trowel creates one durable consumer per destination, and NATS 2.15 defaults to 1,000 consumers per stream.

## Install from a GitHub release archive

Each [GitHub release](https://github.com/wyrd-company/trowel/releases) provides `trowel_<version>_linux_<x86_64|aarch64>.tar.gz` and `checksums.txt`, containing the binary, `config.example.yml`, and `packaging/trowel.service`.

1. Verify the checksum, select the archive matching your host architecture (`x86_64` or `aarch64`), extract the binary and example configuration, and install them:

```bash
arch="$(uname -m)"
archive="$(ls trowel_*_linux_"${arch}".tar.gz)"
sha256sum --check --ignore-missing checksums.txt
tar -xzf "${archive}" trowel config.example.yml
sudo install -m 0755 trowel /usr/local/bin/trowel
sudo install -d -m 0755 /etc/trowel /etc/trowel/conf.d
sudo install -m 0644 config.example.yml /etc/trowel/config.yml
```

2. Edit `/etc/trowel/config.yml` for your NATS server, webhooks, and relays, ensure a JetStream stream covers every configured subject (for `config.example.yml`, `github.>` and `dlq.>`), export every `${NAME}` variable referenced by the file, validate it, and start Trowel:

```bash
sudoedit /etc/trowel/config.yml
export NATS_URL=nats://127.0.0.1:4222
export GITHUB_WEBHOOK_SECRET=<github-webhook-secret>
export DEPLOY_HMAC_SECRET=<deploy-hmac-secret>
trowel -config /etc/trowel/config.yml -validate
trowel -config /etc/trowel/config.yml
```

Replace `<github-webhook-secret>` and `<deploy-hmac-secret>` with your shared secrets (or adjust the variables to match your edited `config.yml`).

3. From another terminal, confirm Trowel finished startup:

```bash
curl -sf http://127.0.0.1:8080/readyz
```

`ready` confirms the process is serving webhooks and consuming from JetStream.

## Run in a dev container

To install Trowel as an s6-overlay service inside a dev container, see [Run Trowel in a dev container](run-in-a-dev-container.md).
