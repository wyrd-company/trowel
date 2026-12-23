#!/usr/bin/env bash

# Records Trowel's documentation captures in docs/user/assets/ with vhs inside
# a container that also has trowel, nats-server, and the nats CLI.
# Pass one or more targets (demo, reload, secrets-rotation, dlq-replay,
# install-and-start, devcontainer-service, validate-ready), or no arguments to
# record all captures. Needs Docker; gifsicle is optional.
set -euo pipefail

repo_root="$(cd "$(dirname "$0")/../.." && pwd)"
image=trowel-demo:local

targets=("$@")
if [ "${#targets[@]}" -eq 0 ]; then
    targets=(demo reload secrets-rotation dlq-replay install-and-start devcontainer-service validate-ready)
fi

docker build --file "${repo_root}/docs/demo/Dockerfile" --tag "${image}" "${repo_root}"

for target in "${targets[@]}"; do
    case "${target}" in
        demo)
            tape="docs/demo/demo.tape"
            out="docs/user/assets/demo.gif"
            ;;
        reload)
            tape="docs/demo/reload.tape"
            out="docs/user/assets/reload.gif"
            ;;
        secrets-rotation)
            tape="docs/demo/secrets-rotation.tape"
            out="docs/user/assets/secrets-rotation.gif"
            ;;
        dlq-replay)
            tape="docs/demo/dlq-replay.tape"
            out="docs/user/assets/dlq-replay.gif"
            ;;
        install-and-start)
            tape="docs/demo/install-and-start.tape"
            out="docs/user/assets/install-and-start.gif"
            ;;
        devcontainer-service)
            tape="docs/demo/devcontainer-service.tape"
            out="docs/user/assets/devcontainer-service.gif"
            ;;
        validate-ready)
            tape="docs/demo/validate-ready.tape"
            out="docs/user/assets/validate-ready.png"
            ;;
        *)
            echo "unknown capture target: ${target}" >&2
            exit 2
            ;;
    esac
    docker run --rm --volume "${repo_root}:/vhs" --workdir /vhs "${image}" "${tape}"
    if [[ "${out}" == *.gif ]] && command -v gifsicle >/dev/null 2>&1; then
        tmp_out="$(mktemp "${repo_root}/${out}.XXXXXX")"
        gifsicle -O3 --lossy=40 "${repo_root}/${out}" --output "${tmp_out}"
        mv -f "${tmp_out}" "${repo_root}/${out}"
        chmod 0644 "${repo_root}/${out}"
    else
        tmp_out="$(mktemp "${repo_root}/${out}.XXXXXX")"
        cp "${repo_root}/${out}" "${tmp_out}"
        mv -f "${tmp_out}" "${repo_root}/${out}"
        chmod 0644 "${repo_root}/${out}"
    fi
    echo "Wrote ${out}"
done
