---
title: Secrets, signing, and redaction
product: trowel
---

Trowel keeps secret loading, request verification and signing, and HTTP display URL redaction explicit so operators can see which values stay out of YAML, logs, and telemetry and which headers pass through to destinations. For setup instructions, see [Configure secrets with files, OpenBao, or Vault](configure-secrets.md). For field definitions, see [Configuration reference](reference/configuration-reference.md).

## Three secret forms

Every secret field (`secret`, `public_key`, `private_key`) accepts exactly one of three forms:

| Form | When read | Trade-off |
| --- | --- | --- |
| Inline (`secret: ${NAME}`) | At load time from the process environment | Simplest for local development, including launcher-sourced env files such as `/etc/trowel/trowel.env` or `/run/openbao/secrets/trowel.env`, but rotating requires restarting Trowel because `${NAME}` reads startup environment variables. |
| File (`secret_file`) | At startup and on every `SIGHUP` or config reload (whitespace trimmed) | Works with container mounts and secret-agent files without restarting when the underlying file is updated in place or via atomic rename. Note that service-manager snapshots such as systemd `LoadCredential` capture file contents at service start, so rotating a `LoadCredential` secret still requires restarting the service rather than sending `SIGHUP`. |
| Vault (`secret_vault`) | At startup and on every reload from OpenBao or Vault KV v2 | Centralizes rotation and policy; each secret path is read once per load even when multiple fields reference it, and `SIGHUP` picks up new KV versions without a restart. |

`nats.creds` supports only `creds_file` and `creds_vault` (holding the full text of a NATS `.creds` file).

## OpenBao and Vault trust boundaries

- **Explicit addresses only:** Trowel never reads ambient `VAULT_*` or `BAO_*` environment variables automatically; an operator must set `vault.address` (optionally referencing `${VAULT_ADDR}`). Plain `http://` is accepted only on loopback hosts; remote servers require `https://`, and local sockets use `unix:///absolute/path`.
- **Three auth models:** Omitting `vault.auth` sends no token (for sockets or agents such as [Wyrwood](/docs/wyrwood) or OpenBao Agent that inject tokens); `token_file` sends a token without revoking it; `approle` logs in with `role_id` and `secret_id_file` (never inline), reads all secrets, and revokes the login token immediately.
- **Fail closed:** Any missing secret, missing field, non-string value, or denied read aborts startup or keeps the previous generation on reload.

## Signing and header hygiene

Inbound `verify` and outbound `sign` share three strategies (`hmac` over the raw body, `ed25519` over `<unix seconds>.<body>` with replay-window tolerance, and `static` exact header matching). When forwarding webhooks, Trowel strips hop-by-hop transport headers (`Host`, `Content-Length`, `Connection`, and similar) and the configured `static` verification header so that shared token is not relayed downstream. Other inbound application headers—including cryptographic signature headers and any custom authentication headers not configured as `verify.static.header`—pass through unless you filter or replace them with `transform.headers`.

## HTTP destination URL redaction and `show`

Webhook destination URLs often embed API tokens in paths or query parameters. In logs, `Relay-Error` headers, and OpenTelemetry spans, Trowel names an HTTP destination using its display URL rather than the fully expanded URL:

- When `http.url` contains `${NAME}` references, each reference stays unexpanded (for example `https://${HOOK_HOST}/services/${HOOK_TOKEN}`) unless `http.show` explicitly lists that variable name (`show: [HOOK_HOST]` renders `https://hooks.example.test/services/${HOOK_TOKEN}`).
- Literal URL userinfo (`https://user:pass@host`) is replaced with `REDACTED:REDACTED` when the scheme, `://`, and `@` are written literally and no authority variable injects delimiter characters.
- When `http.url` contains no `${NAME}` references (or userinfo boundaries are ambiguous), Trowel cannot tell which path or query segment is sensitive, so it displays only the scheme, host, and port.
