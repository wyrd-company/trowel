---
title: Run Trowel in a dev container
product: trowel
---

Install Trowel inside a Debian or Ubuntu dev container running [s6-overlay](https://github.com/just-containers/s6-overlay) 3 (`/init` as PID 1), supply your own configuration and snippets, and wire secrets from OpenBao Agent or Ansible. For the generated list of Feature options, `installsAfter` dependencies, and installed file paths, see [Dev container Feature reference](reference/devcontainer-feature-reference.md).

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

The Feature's major version tracks Trowel's. By default it writes a starter `/etc/trowel/config.yml` (serving `POST /hooks/example` to `trowel.example`) and an empty `/etc/trowel/conf.d`. A JetStream stream must cover `trowel.example` before publishes succeed; if NATS is unreachable at boot, s6 restarts Trowel until NATS comes up.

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

## 3. Supply secrets with OpenBao Agent or `*_vault`

The s6 launcher (`/usr/local/bin/trowel-service`) loads `NAME=value` pairs from `/run/openbao/secrets/trowel.env` whenever that file exists, preserving variables already set in the container environment. When the OpenBao Agent Feature (`ghcr.io/wyrd-company/devcontainers/openbao-agent`) is installed, Trowel's `s6-rc` service waits for `openbao-secrets` before starting:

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

You can also use Trowel's native `*_vault` references directly inside a dev container; see [Configure secrets with files, OpenBao, or Vault](configure-secrets.md).

## 4. Coordinate startup with the Ansible Feature

When `ghcr.io/wyrd-company/devcontainers/ansible` is installed in the same dev container, the Trowel Feature installs after it and adds an `s6-rc` dependency on `ansible-setup`. Trowel starts only after `ansible-setup` succeeds, allowing Ansible to render `/etc/trowel` and secret files first. If `ansible-setup` fails, Trowel does not start. Without the Ansible Feature, Trowel starts without that dependency.

## 5. Reload and verify the running service

Reload Trowel on demand inside the dev container (for example after rotating a secret):

```bash
sudo /command/s6-svc -h /run/service/trowel
```

Verify the service is ready:

```bash
curl -sf http://127.0.0.1:8080/readyz
```

`ready` confirms NATS is connected and every configured consumer is active.
