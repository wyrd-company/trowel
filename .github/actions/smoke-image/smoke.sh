#!/usr/bin/env bash
set -euo pipefail

image_ref="$1"
version="$2"
shift 2

expected_elf_machine() {
    case "$1" in
        linux/amd64) echo "3e00" ;;
        linux/arm64) echo "b700" ;;
        *)
            echo "unsupported smoke-test platform: $1" >&2
            return 1
            ;;
    esac
}

scratch="$(mktemp -d)"
network="trowel-smoke-${scratch##*.}"
nats="$network-nats"
container="$network-app"
cleanup() {
    docker rm -f "$container" "$nats" >/dev/null 2>&1 || true
    docker network rm "$network" >/dev/null 2>&1 || true
    rm -rf "$scratch"
}
trap cleanup EXIT

cat > "$scratch/config.yml" <<'YAML'
server:
  listen: 0.0.0.0:8080
nats:
  url: nats://nats:4222
webhooks:
  - path: /hooks/smoke
    subject: trowel.smoke
YAML

docker network create "$network" >/dev/null
docker run --detach --name "$nats" --network "$network" --network-alias nats \
    nats:2.15.4-alpine@sha256:fa092d225d8f01cf6a2e8dd0cb51f2dc9457a4cabc47996c18eb1c0bd79aa523 -js >/dev/null
for platform in "$@"; do
    want_machine="$(expected_elf_machine "$platform")"
    docker create --platform "$platform" --name "$container" --network "$network" \
        --env TROWEL_CONFIG=/tmp/trowel-smoke.yml "$image_ref" >/dev/null
    docker cp "$scratch/config.yml" "$container:/tmp/trowel-smoke.yml"
    docker start "$container" >/dev/null
    for attempt in {1..30}; do
        if docker exec "$container" wget -q -O /dev/null http://127.0.0.1:8080/readyz; then
            got_machine="$(docker exec "$container" od -An -tx1 -j18 -N2 /usr/local/bin/trowel | tr -d ' \n')"
            if [[ "$got_machine" != "$want_machine" ]]; then
                echo "expected ELF e_machine $want_machine for $platform, got $got_machine" >&2
                exit 1
            fi
            docker logs "$container" 2>&1 | jq -es --arg version "$version" \
                'any(.[]; .msg == "trowel starting" and .version == $version)' >/dev/null
            echo "Trowel $version passed /readyz and ELF architecture check ($platform, $got_machine)."
            break
        fi
        if [[ "$attempt" == 30 ]]; then
            docker logs "$container"
            exit 1
        fi
        sleep 2
    done
    docker rm -f "$container" >/dev/null
done
