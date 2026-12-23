#!/usr/bin/env bash

# Records docs/user/assets/demo.gif and docs/user/assets/reload.gif with vhs
# inside a container that also has trowel, nats-server, and the nats CLI.
# Pass "demo" or "reload" to record a single capture, or no arguments for both.
# Needs Docker; gifsicle is optional.
set -euo pipefail

repo_root="$(cd "$(dirname "$0")/../.." && pwd)"
image=trowel-demo:local

targets=("$@")
if [ "${#targets[@]}" -eq 0 ]; then
    targets=(demo reload)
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
        *)
            echo "unknown capture target: ${target} (expected demo or reload)" >&2
            exit 2
            ;;
    esac
    docker run --rm --volume "${repo_root}:/vhs" --workdir /vhs "${image}" "${tape}"
    if command -v gifsicle >/dev/null 2>&1; then
        tmp_gif="$(mktemp "${repo_root}/${out}.XXXXXX")"
        gifsicle -O3 --lossy=40 "${repo_root}/${out}" --output "${tmp_gif}"
        mv -f "${tmp_gif}" "${repo_root}/${out}"
        chmod 0644 "${repo_root}/${out}"
    fi
    echo "Wrote ${out}"
done
