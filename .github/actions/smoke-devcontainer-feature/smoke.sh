#!/usr/bin/env bash
set -euo pipefail

feature_ref="$1"
collection_ref="$2"
version="$3"
files_directory="$4"

scratch="$(mktemp -d)"
image="trowel-feature-smoke:${scratch##*.}"
cleanup() {
    docker image rm "$image" >/dev/null 2>&1 || true
    rm -rf "$scratch"
}
trap cleanup EXIT

oras pull "$collection_ref" --output "$scratch/collection"
jq -e --arg version "$version" 'any(.features[]; .id == "trowel" and .version == $version)' \
    "$scratch/collection/devcontainer-collection.json" >/dev/null

mkdir -p "$scratch/.devcontainer/release-assets"
archive="$files_directory/trowel_${version}_linux_x86_64.tar.gz"
cp "$files_directory/checksums.txt" "$archive" "$scratch/.devcontainer/release-assets/"
cat > "$scratch/.devcontainer/Dockerfile" <<'DOCKERFILE'
FROM ghcr.io/wyrd-company/devcontainers/base:noble@sha256:8638065a16c93ca52116eea6e3ce26ba4039a51171432530c8c1e0a4cd4eea20
COPY release-assets /tmp/trowel-release-assets
ENV TROWEL_RELEASE_ASSETS_DIR=/tmp/trowel-release-assets
DOCKERFILE
jq -n --arg ref "$feature_ref" --arg version "$version" '{
    build: {dockerfile: "Dockerfile"},
    features: {($ref): {version: $version}}
}' > "$scratch/.devcontainer/devcontainer.json"

npx --yes --package @devcontainers/cli@0.89.0 devcontainer build --workspace-folder "$scratch" --image-name "$image"
docker run --rm --network none --entrypoint /bin/bash "$image" -ec '
    test -x /usr/local/bin/trowel-service
    test -f /etc/s6-overlay/s6-rc.d/trowel/type
    test -f /etc/trowel/config.yml
    /usr/local/bin/trowel -validate -config /etc/trowel/config.yml
'
expected="$(tar -xOzf "$archive" trowel | sha256sum)"
installed="$(docker run --rm --network none --entrypoint sha256sum "$image" /usr/local/bin/trowel)"
test "${expected%% *}" = "${installed%% *}"
