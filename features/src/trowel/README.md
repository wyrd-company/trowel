# Trowel

Installs [Trowel](https://wyrd.foo/docs/trowel), a webhook and [NATS JetStream](https://nats.io) relay, and runs it as an [s6-overlay](https://github.com/just-containers/s6-overlay) longrun service. The Feature requires a Debian/Ubuntu image with s6-overlay 3, such as `ghcr.io/wyrd-company/devcontainers/base`, and supports `amd64` and `arm64`.

```json
{
  "image": "ghcr.io/wyrd-company/devcontainers/base:noble",
  "overrideCommand": false,
  "features": {
    "ghcr.io/wyrd-company/trowel-features/trowel:0": {}
  }
}
```

## Options

| Option        | Type   | Default                 | Description                                   |
| ------------- | ------ | ----------------------- | --------------------------------------------- |
| `version`     | string | `latest`                | Release to install, such as `0.1.0`.          |
| `listen`      | string | `127.0.0.1:8080`        | Listen address in the starter configuration.  |
| `natsUrl`     | string | `nats://127.0.0.1:4222` | NATS URL in the starter configuration.        |
| `serviceUser` | string | `automatic`             | User that runs Trowel.                        |

## Ansible

With the [Ansible](https://www.ansible.com) Feature, `ghcr.io/wyrd-company/devcontainers/ansible`, installed in the same dev container, Trowel starts only after the Feature's `ansible-setup` s6-rc oneshot succeeds, so Ansible can provision `/etc/trowel` and the secret file first. Trowel's Feature installs after Ansible's and adds the dependency only when that service definition exists. Without the Ansible Feature, Trowel starts as before. The dependency is independent of the [OpenBao](https://openbao.org) Agent Feature's.

## Service user

The s6 service script runs as root only to switch to the service user. It uses a fixed `PATH` and ignores `BASH_ENV`, so a directory or file of that user cannot change what root runs. Trowel then runs with the container's full environment.

With `serviceUser` set to `root`, or `automatic` when no other user exists, Trowel does not get the container's environment, because it can name files that another user can write. It gets:

- a fixed `PATH` of system directories, `HOME` and `USER`
- `TZ`, `LANG`, `LC_ALL` and the proxy variables (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`, in upper or lower case)
- `SSH_AUTH_SOCK`, `BAO_ADDR` and `VAULT_ADDR`
- `TROWEL_LOG_LEVEL`, `OTEL_SDK_DISABLED`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_EXPORTER_OTLP_PROTOCOL`

Put any other variable that the configuration reads in `/run/openbao/secrets/trowel.env`. As root, Trowel starts only when no other user can write that file or its directory. If you mount a directory over `/etc/trowel`, use one that only root can write, not one in the workspace: a command destination in it runs as root, and a read-only mount does not stop another user from editing the source.

Do not set `LD_PRELOAD` or `LD_LIBRARY_PATH` in `containerEnv` to a directory that another user can write. They reach `/init` before any service script runs.

See [Run Trowel in a dev container](https://wyrd.foo/docs/trowel/run-in-a-dev-container) for configuration, the secret file, and installed files.
