# Changelog

## 0.1.3

### Fixes

- Security: in the Dev Container Feature, a user of the container who is not root could get root through the Trowel service, by putting a command in a directory of theirs that is on the container's PATH, or through BASH_ENV. Rebuild the dev container to get the fix. With serviceUser set to root, Trowel now gets only the container variables that the Feature's README lists, and refuses a trowel.env that another user can write; put other variables in that file.

## 0.1.2

### Features

- Restructure Trowel published user documentation into audience and page-kind navigation with an end-to-end event-to-command tutorial, focused how-to guides and explanations, validated downloadable examples, a hot-reload terminal capture, and generated CLI, configuration, and Dev Container Feature references.

### Fixes

- Preserve HTTP relay span names and destination display URLs across the OpenTelemetry update, omit webhook query strings from traces, and document the changes to HTTP and Go runtime metrics and OTLP endpoint settings.

## 0.1.1

### Fixes

- Start the devcontainer Feature's Trowel service only after the Ansible Feature's ansible-setup s6-rc oneshot succeeds when that service is installed, and install after the Ansible Feature. Without the Ansible Feature, Trowel starts as before, and the OpenBao Agent dependency stays independent.
  
  <!-- bump translation: contract-1 `minor` for `trowel` at 0.2.0 is `major` here, so that the next version stays 0.3.0. -->
- Read configuration snippets from the conf.d directory beside the config file, such as /etc/trowel/conf.d. Their webhooks and subjects are added in file name order, a snippet that sets server, nats, or vault already set elsewhere is an error, and Trowel reloads when a snippet is added, changed, or removed. DEB and RPM packages and the devcontainer Feature create an empty /etc/trowel/conf.d.
- Publish the public docs from docs/user in the wyrd.foo format, and point the demo recorder at docs/user/assets.
