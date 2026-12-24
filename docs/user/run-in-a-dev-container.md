---
title: Run Trowel in a dev container
product: trowel
---

Install Trowel inside a Debian or Ubuntu dev container running [s6-overlay](https://github.com/just-containers/s6-overlay) 3 (`/init` as PID 1), supply your own configuration and snippets, and wire secrets from OpenBao Agent or Ansible. For the generated list of Feature options, `installsAfter` dependencies, and installed file paths, see [Dev container Feature reference](reference/devcontainer-feature-reference.md).

![Running the dev container trowel-service launcher with trowel.env secrets, verifying /readyz, and applying a mounted conf.d snippet reload](assets/devcontainer-service.gif)

*The recording shows the pre-populated `/run/openbao/secrets/trowel.env` file, starting the Feature's `/usr/local/bin/trowel-service` launcher against `/etc/trowel/config.yml`, confirming `GET /readyz` returns `200 ready`, dropping a snippet in `/etc/trowel/conf.d/`, confirming `"config reloaded"` picks up the snippet, and sending a `202 Accepted` request to the newly enabled `/hooks/deploy` webhook.*

## Prerequisites

- A Debian or Ubuntu dev container image with s6-overlay 3 and `/init` as PID 1 (such as `ghcr.io/wyrd-company/devcontainers/base:noble`) on `amd64` or `arm64`.
- `"overrideCommand": false` in `devcontainer.json` so `/init` stays PID 1.

## 1. Add the Feature to `devcontainer.json`

Reference `ghcr.io/wyrd-company/trowel-features/trowel:0` and configure `natsUrl` (and any other options from [Dev container Feature reference](reference/devcontainer-feature-reference.md#options)):

```json
{
  "image": "ghcr.io/wyrd-company/devcontainers/base:noble",
  "overrideCommand": false,
  "features": {
    "ghcr.io/wyrd-company/trowel-features/trowel:0": {
      "natsUrl": "nats://nats:4222"
    }
  }
}
```

The Feature's major version tracks Trowel's. Starting with Trowel 0.4.0, update `ghcr.io/wyrd-company/trowel/trowel:0` in existing `devcontainer.json` files to `ghcr.io/wyrd-company/trowel-features/trowel:0` and rebuild the dev container. By default it writes a starter `/etc/trowel/config.yml` (serving `POST /hooks/example` to `trowel.example`) and an empty `/etc/trowel/conf.d`. A JetStream stream must cover `trowel.example` before publishes succeed; if NATS is unreachable at boot, s6 restarts Trowel until NATS comes up.

## 2. Mount a custom configuration directory

Bind-mount a directory containing `config.yml` and an optional `conf.d/` subdirectory over `/etc/trowel`:

```json
{
  "mounts": [
    "source=${localWorkspaceFolder}/.devcontainer/trowel,target=/etc/trowel,type=bind,readonly"
  ]
}
```

Mount the directory rather than a single file: editors that save by atomic rename leave a single-file bind mount pointing at the old inode until the container is rebuilt.

When Trowel runs as `root`, use a source directory that only root can write, not one in the workspace: a command destination in it runs as root, and a read-only mount does not stop another user from editing the source.

## 3. Supply secrets with OpenBao Agent or `*_vault`

The s6 launcher (`/usr/local/bin/trowel-service`) sources `NAME=value` pairs from `/run/openbao/secrets/trowel.env` before `exec`ing Trowel whenever that file exists, preserving variables already set in the container environment. When the OpenBao Agent Feature (`ghcr.io/wyrd-company/devcontainers/openbao-agent`) is installed, Trowel's `s6-rc` service waits for `openbao-secrets` before starting:

```hcl
template {
  destination = "/run/openbao/secrets/trowel.env"
  perms       = "0640"
  contents    = <<-EOT
    {{ with secret "secret/data/trowel/github" -}}
    GITHUB_WEBHOOK_SECRET={{ .Data.data.webhook_secret }}
    {{- end }}
  EOT
}
```

Because `/usr/local/bin/trowel-service` sources `/run/openbao/secrets/trowel.env` once before `exec`, rotating a secret inside `trowel.env` requires **restarting** the s6 service (`sudo /command/s6-svc -r /run/service/trowel`). For zero-restart secret rotation on `SIGHUP`, render a dedicated file read via `*_file` or use Trowel's native `*_vault` references directly; see [Configure secrets with files, OpenBao, or Vault](configure-secrets.md).

When Trowel runs as `root` (`"serviceUser": "root"`), it starts only when no other user can write `trowel.env` or its directory, and it gets only [some of the container's variables](https://github.com/wyrd-company/trowel/blob/main/features/src/trowel/README.md#service-user). Put any other variable that your configuration reads in `trowel.env`.

## 4. Coordinate startup with the Ansible Feature

When `ghcr.io/wyrd-company/devcontainers/ansible` is installed in the same dev container, the Trowel Feature installs after it and adds an `s6-rc` dependency on `ansible-setup`. Trowel starts only after `ansible-setup` succeeds, allowing Ansible to render `/etc/trowel` and secret files first. If `ansible-setup` fails, Trowel does not start. Without the Ansible Feature, Trowel starts without that dependency.

## 5. Reload or restart and verify the service

- **Reload configuration, snippets, mutable `*_file` secrets, or `*_vault` secrets:**

```bash
sudo /command/s6-svc -h /run/service/trowel
```

- **Restart after updating `/run/openbao/secrets/trowel.env` or `server` settings:**

```bash
sudo /command/s6-svc -r /run/service/trowel
```

Check Trowel's service logs for `"msg":"config reloaded"` (after `-h`) or `"msg":"http listening"` (after `-r`) and send a test request to confirm the updated route or secret took effect. Use `curl -sf http://127.0.0.1:8080/readyz` to verify initial startup completed (`ready`), keeping in mind that `/readyz` does not flip to `503` on a rejected reload.
