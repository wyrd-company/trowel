# Changelog

## 0.4.1

### Fixes

- Security: in the Dev Container Feature, a user of the container who is not root could get root through the Trowel service, by putting a command in a directory of theirs that is on the container's PATH, or through BASH_ENV. Rebuild the dev container to get the fix. With serviceUser set to root, Trowel now gets only the container variables that the Feature's README lists, and refuses a trowel.env that another user can write; put other variables in that file.

## 0.4.0

### Breaking

- The Trowel Dev Container Feature moved to `ghcr.io/wyrd-company/trowel-features/trowel`. Replace `ghcr.io/wyrd-company/trowel/trowel:0` with `ghcr.io/wyrd-company/trowel-features/trowel:0` in existing `devcontainer.json` files and rebuild the dev container.

### Fixes

- Preserve HTTP relay span names and destination display URLs across the OpenTelemetry update, omit webhook query strings from traces, and document the changes to HTTP and Go runtime metrics and OTLP endpoint settings.
- Use NATS 2.15.3 in the example Compose stack and document how to upgrade and roll back its JetStream volume.

## 0.3.0

### Breaking

- Start the devcontainer Feature's Trowel service only after the Ansible Feature's ansible-setup s6-rc oneshot succeeds when that service is installed, and install after the Ansible Feature. Without the Ansible Feature, Trowel starts as before, and the OpenBao Agent dependency stays independent.
  
  <!-- bump translation: contract-1 `minor` for `trowel` at 0.2.0 is `major` here, so that the next version stays 0.3.0. -->

### Features

- Read configuration snippets from the conf.d directory beside the config file, such as /etc/trowel/conf.d. Their webhooks and subjects are added in file name order, a snippet that sets server, nats, or vault already set elsewhere is an error, and Trowel reloads when a snippet is added, changed, or removed. DEB and RPM packages and the devcontainer Feature create an empty /etc/trowel/conf.d.

### Fixes

- Publish the public docs from docs/user in the wyrd.foo format, and point the demo recorder at docs/user/assets.

## 0.2.0

### Features

- Export OpenTelemetry traces, metrics, and logs, configured with the standard OTEL_* environment variables, and carry W3C trace context from webhooks through JetStream to HTTP and command destinations and dead letters.
- Reload the configuration when its file changes or on SIGHUP, keeping the running configuration when the new one fails to load, validate, resolve its secrets, or start.
- SIGHUP reloads the configuration instead of stopping the process, and the systemd unit maps systemctl reload trowel to it.
- Name HTTP destinations in logs, dead-letter Relay-Error headers, and spans by their URL as written, with ${NAME} references left unexpanded unless the new http.show lists them and userinfo redacted. A URL written without references shows only its scheme, host, and port, where it previously appeared in full.

### Fixes

- Keep generated Python bytecode out of the repository.
- Publish Linux packages with the AUR service installation profile.
- Document trace continuity from a central webhook publisher to satellite relays with distinct durable consumers.

## 0.1.0

### Features

- Relay HTTP webhooks into NATS JetStream and JetStream messages to HTTP endpoints or commands, with secrets read inline, from files, or from OpenBao or Vault over https or a unix socket, published as a container image, APT, RPM, and AUR packages, and an s6-overlay devcontainer Feature.
