# Contributing to Trowel

## Reporting an issue

Open a [GitHub issue](https://github.com/wyrd-company/trowel/issues). For a bug, include the Trowel version, installation method, what you expected, and steps or a redacted configuration that reproduces the problem. For a proposal, describe the workflow you want to support.

## Setting up

Open the repository in its dev container. On Linux outside the container, install the Go version in [go.mod](go.mod), [Task](https://taskfile.dev/), [uv](https://docs.astral.sh/uv/), Node.js with npm, Docker with Compose, jq, and ShellCheck. Then run:

```sh
task setup
```

Add `$HOME/.local/bin` and the Go binary directory to your `PATH` if your shell omits them. The setup task installs the check tools. Run `task hooks:install` from a standalone clone to enable formatting, linting, and Conventional Commit checks. Git worktrees share their repository's installed hooks.

## Making a change

Branch from `main` and use a short name such as `fix/relay-timeout` or `docs/install-guide`. Use [Conventional Commits](https://www.conventionalcommits.org/). Open a pull request against `main` with the reason for the change and what you verified. Link the issue if there is one. A reviewer checks the change against the repository standards and the evidence in the pull request. GitHub runs the repository, container, and Dev Container Feature checks. The [release rehearsal](.github/workflows/rehearse.yml) also builds and tests staged release artifacts for pull requests from branches in this repository.

Use `task dev` to run the Compose stack and rebuild Trowel when its Go sources or build inputs change. Use `task down` to stop the stack. In a fresh clone, build the binary and validate a copy of the example configuration with sample values:

```sh
task build
cp config.example.yml config.yml
export NATS_URL=nats://127.0.0.1:4222 GITHUB_WEBHOOK_SECRET=change-me DEPLOY_HMAC_SECRET=change-me-too
task validate CONFIG=config.yml
```

## Checking a change

```sh
task format
task check
```

Run `task test` for the full Go suite, including the OpenBao tests. Use `TROWEL_BAO` to select an executable other than `bao` on your path. To run one test, give the package and test name:

```sh
task test:one -- ./internal/relay -run '^TestRetryDelay$'
```

The Feature tasks require Docker with support for Linux amd64 containers and the Dev Container CLI. Run `task feature:test`, `task feature:runtime`, or `task feature:root-isolation` to check one part. `task check` runs the CI workflow checks. See the pull request for the separate release rehearsal result.

## Documentation

After changing CLI output, configuration fields or the Dev Container Feature, run `task docs:generate` and commit the generated reference and example. Run `task docs:check` to check the published docs source. Run `task demo` with Docker to refresh the captures in [docs/user/assets](docs/user/assets) from the tapes in [docs/demo](docs/demo).

## Releases

Record user-visible changes with `task intent:add`. Use the `trowel` release unit for code and `trowel-docs` for published documentation-only changes. For example:

```sh
task intent:add -- --release-unit trowel:patch --message 'Describe the user-visible change.'
```

After CI passes on `main`, Trowel uses the direct release route to apply pending intents and publish without a separate release approval. A pull request that adds an intent can therefore start publication when it merges. See the [Intentional release chain](https://intentional.foo/docs/release/release-chain/) for how releases are cut, staged, tested, and retried.

The `trowel` unit publishes GoReleaser archives, DEB and RPM packages, and `checksums.txt` on GitHub. It also publishes the multi-platform image at `ghcr.io/wyrd-company/trowel`, the Feature at `ghcr.io/wyrd-company/trowel-features/trowel`, and APT, RPM, and AUR (`trowel-bin`) packages through the [Wyrd package repository](https://github.com/wyrd-company/repo.wyrd.foo). The code docs hook publishes to wyrd.foo after all four targets are public. The docs-only hook publishes on a `trowel-docs` release. When both units release together, the code hook publishes the docs. For manual docs publication, use [Publish docs](.github/workflows/publish-docs.yml) and give the tag or commit as `ref`.

The Linux package publisher uses `REPO_WYRD_FOO_PUBLISHER_APP_ID` and `REPO_WYRD_FOO_PUBLISHER_PRIVATE_KEY`. The docs publisher uses `WYRD_TOOLS_DOCS_PUBLISHER_APP_ID` and `WYRD_TOOLS_DOCS_PUBLISHER_PRIVATE_KEY`.
