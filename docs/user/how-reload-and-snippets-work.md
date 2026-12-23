---
title: How reload and snippets work
product: trowel
---

Trowel separates configuration into a primary YAML file and an optional `conf.d` directory so provisioning tools, packages, and projects can register independent webhooks and relays without colliding or restarting the process. For step-by-step instructions, see [Manage configuration snippets and hot reload](configure-snippets-and-reload.md).

## Why `conf.d` splits merged and single-owner sections

When Trowel reads `<config>` and `<config dir>/conf.d/*.yml` (and `*.yaml`) in lexical filename order:

- **`webhooks` and `subjects` append across files.** Each file contributes its own entries in load order, while duplicate webhook paths or relay names across any two files fail validation just as they would inside one file.
- **`server`, `nats`, and `vault` belong to one file only.** Setting any of these top-level sections in two files fails validation and names both files, preventing silent overrides between host configuration and snippets.
- **Each file is parsed and expanded independently.** YAML anchors do not cross file boundaries. Per-file YAML syntax, unknown-field, and `${NAME}` expansion errors identify the exact snippet file, and single-owner section conflicts (`server`, `nats`, `vault`) name both conflicting files. Cross-file merged validation errors (such as duplicate webhook paths or relay names) report the merged list index and offending value (for example `webhooks[1]: duplicate path "/orders"`). Dot-prefixed files (such as editor swap files) and non-regular entries are ignored, while symlinks to regular files are followed. A missing `conf.d` directory is treated as empty, whereas an unreadable or non-directory `conf.d` is an error.

## How atomic generation reload works

Trowel watches the directory holding the primary configuration file, the `conf.d` directory beside it (including a `conf.d` created after startup), and the target directory if the primary config path is a symlink. After any filesystem change, Trowel waits 500ms for the directories to go quiet before comparing a digest of all file paths and contents against the last attempt. Sending `SIGHUP` bypasses the digest check so rotated `*_file` and `*_vault` secrets always reload.

Each reload builds a new generation alongside the live one:

1. Read and validate the primary file and all snippets, then resolve every `*_vault` reference.
2. Reuse the live NATS connection unless the `nats` section (including resolved `creds_file` or `creds_vault` contents) changed.
3. Build every webhook handler and destination worker, and prepare (create or update) every durable consumer without admitting messages yet.
4. Atomically switch HTTP routing to the new generation and admit the new consumers.
5. Stop taking new messages on the replaced consumers, drain in-flight deliveries and webhook requests, and drain a replaced NATS connection once no generation references it.

If any error occurs during steps 1 through 3, Trowel logs `config reload failed; keeping current configuration`, aborts the candidate generation, and leaves live traffic unaffected.

## Boundaries of reload

- **Partial NATS consumer updates on step 3 failure:** If preparing consumer N fails after consumers 1..N-1 were already updated on the NATS server, those earlier consumers keep their updated settings on the server even though the candidate generation never took messages from them.
- **Removed relays keep their durable consumers:** Removing a relay or destination stops Trowel from consuming it, but Trowel does not delete durable consumers automatically so queued state is never lost by accident.
- **Changes that require a restart:** Modifying `server` fails a reload, and `${NAME}` placeholders always expand against the environment Trowel inherited at startup. Edits to a file referenced through a snippet symlink outside `conf.d` are not noticed by filesystem watch until a watched directory changes or `SIGHUP` is sent.
