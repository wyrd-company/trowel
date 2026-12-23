---
title: Configure secrets with files, OpenBao, or Vault
product: trowel
---

Keep webhook secrets, signing keys, and NATS credentials out of your YAML configuration by loading them from mounted files (`*_file`) or from OpenBao or Vault KV version 2 (`*_vault`). For how Trowel resolves secrets and redacts URLs, see [Secrets, signing, and redaction](secrets-signing-and-redaction.md). For every `vault` field and default, see [Configuration reference](reference/configuration-reference.md#vault).

![Rotating a file-backed webhook secret on disk and sending SIGHUP so the old token returns 401 and the new token returns 202](assets/secrets-rotation.gif)

*The recording accepts a webhook with `token-v1` (`202 Accepted`), writes `token-v2` to the `secret_file` path and sends `SIGHUP`, confirms `"config reloaded"` in Trowel's log, and shows `token-v1` returning `401 Unauthorized` while `token-v2` returns `202 Accepted`.*

## Prerequisites

- An OpenBao or Vault server (over `https://`, loopback `http://127.0.0.1`, or a local `unix://` socket) when using `*_vault` fields, with a KV version 2 secret holding non-empty string values.
- For `*_file` fields, mounted secret files readable by the user running Trowel.

## Read secrets from files (`*_file`)

Replace any inline `secret`, `public_key`, or `private_key` field with its `*_file` counterpart, or set `nats.creds_file` for NATS credentials. Trowel reads the file at startup and on every reload and trims surrounding whitespace.

```yaml
webhooks:
  - path: /hooks/github
    subject: github.{headers.X-GitHub-Event}
    verify:
      hmac:
        header: X-Hub-Signature-256
        prefix: "sha256="
        secret_file: /run/secrets/github-webhook
```

Set exactly one of the inline, `*_file`, or `*_vault` forms for each secret field.

## Read secrets from OpenBao or Vault (`*_vault`)

1. Add a single `vault` section (in the main configuration file or in one snippet) and choose the authentication mode that matches your environment.

### Inside a Wyrwood container

[Wyrwood](/docs/wyrwood) gives a bound container an OpenBao socket that already carries the container's token, typically `VAULT_ADDR=unix:///run/wyrwood/vault.sock`. Omit `auth` and reference `${VAULT_ADDR}` explicitly (Trowel never reads ambient `VAULT_*` or `BAO_*` variables on its own). Download the validated [vault-wyrwood.yml](examples/vault-wyrwood.yml) example:

```yaml
vault:
  address: ${VAULT_ADDR}
  kv_mount: kv
```

### Behind an OpenBao Agent or Proxy

When an agent or proxy runs with `use_auto_auth_token`, omit `auth` and point `address` at its listener (`unix:///run/openbao/agent.sock` or `http://127.0.0.1:8100`):

```yaml
vault:
  address: unix:///run/openbao/agent.sock
  kv_mount: secret
```

### Over HTTPS with AppRole or a token file

Configure `https://` with optional `ca_file` (absolute PEM path) and either `auth.approle` or `auth.token_file`:

```yaml
vault:
  address: https://openbao.example.internal:8200
  namespace: team-a
  ca_file: /etc/trowel/openbao-ca.pem
  kv_mount: secret
  timeout: 10s
  auth:
    approle:
      mount: approle
      role_id: ${TROWEL_VAULT_ROLE_ID}
      secret_id_file: /run/secrets/openbao-secret-id
```

Grant the AppRole read access to the KV version 2 data path:

```hcl
path "secret/data/trowel/*" {
  capabilities = ["read"]
}
```

2. Reference KV version 2 fields with `*_vault` (`secret_vault`, `public_key_vault`, `private_key_vault`, or `nats.creds_vault`). Omit `mount` so each reference inherits `vault.kv_mount` (`kv` in the Wyrwood example or `secret` in the OpenBao Agent and AppRole examples); set `mount` only when one secret lives on a different mount:

```yaml
verify:
  hmac:
    header: X-Hub-Signature-256
    prefix: "sha256="
    secret_vault:
      path: trowel/github
      field: webhook-secret
```

3. Validate the configuration structure without contacting the server:

```bash
trowel -config /etc/trowel/config.yml -validate
```

4. Start Trowel and confirm startup succeeds without `resolve vault secrets` errors (`curl -sf http://127.0.0.1:8080/readyz` returns `ready`). If you added `*_vault` to an already running process and reloaded it, verify `"msg":"config reloaded"` in the service logs rather than relying on `/readyz`, because `/readyz` stays `200` even after a rejected reload.

## Rotate secrets without restarting

After updating a mutable `*_file` secret on disk or writing a new KV version in OpenBao or Vault, send `SIGHUP` so Trowel re-reads every secret reference and reconnects to NATS if `nats.creds_file` or `nats.creds_vault` changed:

```bash
sudo systemctl reload trowel
```

Confirm `"msg":"config reloaded"` in the service logs (see [Manage configuration snippets and hot reload](configure-snippets-and-reload.md#4-verify-the-reload-succeeded)) and verify that a request authenticated with the rotated secret succeeds while the old secret is rejected (`401`). If your secret comes from a process-startup snapshot (such as systemd `LoadCredential` or a launcher environment file), restart the service instead of reloading.
