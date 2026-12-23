#!/usr/bin/env bash
set -euo pipefail

feature="$1"
collection="$2"
tag="$3"
version="$4"
digest_file="$5"
collection_digest_file="$6"
metadata=features/src/trowel/devcontainer-feature.json
source_url="https://github.com/$GITHUB_REPOSITORY"

test "$feature" = "$collection/trowel"
jq -e --arg version "$version" '.id == "trowel" and .version == $version' "$metadata" >/dev/null
feature_metadata="$(jq -c . "$metadata")"

scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
npx --yes --package @devcontainers/cli@0.89.0 devcontainer features package features/src --output-folder "$scratch/packages"

(
    cd "$scratch/packages"
    printf '{}\n' > config.json
    config=(--image-spec v1.0 --config config.json:application/vnd.devcontainers)
    source=(--annotation "org.opencontainers.image.source=$source_url")
    oras push "${config[@]}" "${source[@]}" --annotation "dev.containers.metadata=$feature_metadata" \
        --format json "$feature:$tag" devcontainer-feature-trowel.tgz:application/vnd.devcontainers.layer.v1+tar \
        > feature-manifest.json
    oras push "${config[@]}" "${source[@]}" --format json "$collection:$tag" \
        devcontainer-collection.json:application/vnd.devcontainers.collection.layer.v1+json > collection-manifest.json
)
jq -er '.digest | select(test("^sha256:[0-9a-f]{64}$"))' "$scratch/packages/feature-manifest.json" > "$digest_file"
jq -er '.digest | select(test("^sha256:[0-9a-f]{64}$"))' "$scratch/packages/collection-manifest.json" > "$collection_digest_file"
