#!/usr/bin/env bash

# Fails when a process of vscode can influence what Trowel's s6 service does as
# root. The container's PATH begins with a directory of vscode that holds a copy
# of every command, and BASH_ENV names a file of vscode. Then vscode restarts
# the service through the sudo rules of the base image. Runs with and without
# S6_KEEP_ENV=1.
#
# usage: root-isolation.sh <vscode|root>, the account that Trowel runs as
set -euo pipefail

user="${1:?usage: root-isolation.sh <vscode|root>}"
repo_root="$(cd "$(dirname "$0")/../../.." && pwd)"
test_dir="${repo_root}/features/test/trowel"
base_image="${BASE_IMAGE:-ghcr.io/wyrd-company/devcontainers/base:noble}"
nats_image="$(docker compose --file "${repo_root}/docker-compose.yml" config --images nats)"
suffix="${RANDOM}-$$"
network="trowel-root-${suffix}"
nats="trowel-root-nats-${suffix}"
name="trowel-root-${suffix}"
image="trowel-feature-root:${suffix}"
planted_image="${image}-planted"
planted=/opt/planted
service=/run/service/trowel
secret_dir=/run/openbao/secrets

cleanup() {
    docker rm --force --volumes "${name}-default" "${name}-keep-env" "${nats}" >/dev/null 2>&1 || true
    docker network rm "${network}" >/dev/null 2>&1 || true
    docker image rm --force "${planted_image}" "${image}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

fail() {
    echo "FAIL: ${label}: $1" >&2
    docker logs --tail 20 "${name}" >&2 || true
    exit 1
}

# as <user> <script>: runs a script in the container with a clean environment.
as() {
    docker exec --user "$1" "${name}" /usr/bin/env -i \
        PATH=/command:/usr/sbin:/usr/bin:/sbin:/bin /bin/bash -c "$2"
}

# wait_trowel [previous PID]: sets trowel_pid once a new Trowel process is ready.
wait_trowel() {
    local _
    for _ in $(seq 1 120); do
        trowel_pid="$(as root "pgrep --full --exact '/usr/local/bin/trowel -config /etc/trowel/config.yml'" || true)"
        if [ -n "${trowel_pid}" ] && [ "${trowel_pid}" != "${1:-}" ] \
            && as root 'curl --fail --silent http://127.0.0.1:8080/readyz' >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.5
    done
    fail "Trowel did not start."
}

restart() {
    as vscode "sudo -n /command/s6-svc -r ${service}"
}

# What the commands and the BASH_ENV file of vscode recorded as root in Trowel's
# service directory, where s6 starts the service. Services of the base image run
# in other directories.
ran_as_root() {
    as root "grep -E '^UID 0 .*/trowel\$' /var/log/planted.log | sort -u"
}

has_variable() {
    grep -qxF -- "$1" <<<"${environment}" || fail "Trowel did not get $1."
}

# check <case> [docker run option...]
check() {
    local name="${name}-$1" label="${base_image}, service as ${user}, $1" environment ran home
    shift
    docker run --detach --name "${name}" --network "${network}" "$@" \
        --env "PATH=${planted}/bin:${image_path}" \
        --env "BASH_ENV=${planted}/bash-env" \
        --env SAMPLE_RUNTIME_VALUE=sample-runtime-value \
        --env VAULT_ADDR=unix:///run/sample/vault.sock \
        "${planted_image}" >/dev/null
    wait_trowel
    restart
    wait_trowel "${trowel_pid}"

    ran="$(ran_as_root)"
    [ -z "${ran}" ] || fail "root ran what vscode planted:"$'\n'"${ran}"

    [ "$(as root "stat -c %U /proc/${trowel_pid}")" = "${user}" ] || fail "Trowel does not run as ${user}."
    environment="$(as "${user}" "tr '\\0' '\\n' </proc/${trowel_pid}/environ")"
    home="$(as root "getent passwd ${user} | cut -d: -f6")"
    has_variable "HOME=${home}"
    has_variable "USER=${user}"
    has_variable VAULT_ADDR=unix:///run/sample/vault.sock
    if [ "${user}" = root ]; then
        has_variable PATH=/command:/usr/sbin:/usr/bin:/sbin:/bin
        ! grep -qE 'planted|SAMPLE_RUNTIME_VALUE' <<<"${environment}" \
            || fail "root Trowel got the container's environment."
        check_root_secrets
    else
        grep -q "^PATH=.*${planted}/bin:${image_path}\$" <<<"${environment}" \
            || fail "Trowel did not get the container's PATH."
        has_variable SAMPLE_RUNTIME_VALUE=sample-runtime-value
    fi

    # The planted files must be able to record root, or the check proves nothing.
    docker exec --workdir "${service}" "${name}" "${planted}/bin/bash" -c true
    ran="$(ran_as_root)"
    grep -q 'ran bash' <<<"${ran}" || fail "the planted commands do not record root."
    grep -q 'loaded BASH_ENV' <<<"${ran}" || fail "the planted BASH_ENV does not record root."
    echo "ok: ${label}: vscode cannot influence what root does."
}

refusals() {
    docker logs "${name}" 2>&1 | grep -c 'another account can change' || true
}

# As root, Trowel reads the secret file only when no other account can write or replace it.
check_root_secrets() {
    local environment change path before _
    as root "install -d -m 0755 ${secret_dir} && echo SAMPLE_SECRET=sample-secret >${secret_dir}/trowel.env"
    restart
    wait_trowel "${trowel_pid}"
    environment="$(as "${user}" "tr '\\0' '\\n' </proc/${trowel_pid}/environ")"
    has_variable SAMPLE_SECRET=sample-secret
    for change in "chown vscode ${secret_dir}/trowel.env" "chown vscode ${secret_dir}" \
        "chmod o+w ${secret_dir}/trowel.env" "chmod o+w ${secret_dir}"; do
        path="${change##* }"
        as root "${change}"
        before="$(refusals)"
        restart
        for _ in $(seq 1 60); do
            [ "$(refusals)" -eq "${before}" ] || break
            sleep 0.5
        done
        [ "$(refusals)" -gt "${before}" ] || fail "root Trowel did not refuse ${path} after ${change}."
        ! as root "pgrep --full --exact '/usr/local/bin/trowel -config /etc/trowel/config.yml'" >/dev/null \
            || fail "root Trowel started with variables from ${path} after ${change}."
        as root "chown root ${path} && chmod o-w ${path}"
    done
}

docker network create "${network}" >/dev/null
docker run --detach --name "${nats}" --network "${network}" "${nats_image}" --jetstream >/dev/null

docker build --file "${test_dir}/runtime.Dockerfile" \
    --build-arg "BASE_IMAGE=${base_image}" \
    --build-arg "NATS_URL=nats://${nats}:4222" \
    --build-arg "SERVICE_USER=${user}" \
    --tag "${image}" "${repo_root}/features/src/trowel"
docker build --file "${test_dir}/root-isolation.Dockerfile" \
    --build-arg "IMAGE=${image}" \
    --tag "${planted_image}" "${test_dir}"
image_path="$(docker image inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "${image}" | sed -n 's/^PATH=//p')"

check default &
default_check=$!
check keep-env --env S6_KEEP_ENV=1 &
keep_env_check=$!
failed=0
wait "${default_check}" || failed=1
wait "${keep_env_check}" || failed=1
exit "${failed}"
