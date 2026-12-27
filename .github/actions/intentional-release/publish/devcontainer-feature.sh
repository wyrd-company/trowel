#!/usr/bin/env bash
# Publishes a staged Dev Container Feature by tagging its exact verified digest
# with the release version tag and, when FLOATING_TAGS is true on a stable
# release, floating major.minor, major (from 1.0.0) and latest tags, and the
# verified collection metadata with its latest tag. Re-runs are idempotent when
# a tag already resolves to the staged digest and fail if the exact version tag
# already points to a different digest.
#
# Usage: devcontainer-feature.sh <descriptor.json>
# Environment:
#   VERSION        the release unit's SemVer version
#   FLOATING_TAGS  "true" to also move the Feature's major.minor, major (>=1.0) and latest, and the collection's latest, on stable releases
#   WAIT_SECONDS   seconds to wait for GHCR to serve every published tag (default 60)
#   POLL_SECONDS   seconds between verification polls (default 5)
set -euo pipefail

descriptor="${1:?the staged Feature descriptor path is required}"
version="${VERSION:?VERSION is required}"
floating_tags="${FLOATING_TAGS:-false}"
wait_seconds="${WAIT_SECONDS:-60}"
poll_seconds="${POLL_SECONDS:-5}"
plan=".github/intentional/plan.json"

if [[ ! -f "$descriptor" ]]; then
  echo "::error::Staged Feature descriptor $descriptor is missing."
  exit 1
fi

plan_unit="$(jq -er '.targets["devcontainer-feature"].release_unit' "$plan")"
collection="ghcr.io/$(jq -er '.targets["devcontainer-feature"].consumer_path.namespace' "$plan")"
feature="$collection/$(jq -er '.targets["devcontainer-feature"].consumer_path.feature_id' "$plan")"
staged_feature="$(jq -er '.feature' "$descriptor")"
staged_collection="$(jq -er '.collection' "$descriptor")"
digest="$(jq -er '.digest' "$descriptor")"
collection_digest="$(jq -er '.collection_digest' "$descriptor")"

if [[ "$staged_feature" != "$feature" || "$staged_collection" != "$collection" ]]; then
  echo "::error::Staged Feature $staged_feature in $staged_collection does not match plan Feature $feature in $collection."
  exit 1
fi
for staged_digest in "$digest" "$collection_digest"; do
  if [[ ! "$staged_digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "::error::Staged digest '$staged_digest' is not a sha256:<64-hex> digest."
    exit 1
  fi
done

version_tag="${version%%+*}"
if [[ ! "$version_tag" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "::error::Release version '$version' is not a valid SemVer tag."
  exit 1
fi

# Every tag the release publishes, and the digest each must resolve to, with
# the exact version first.
refs=("$feature:$version_tag")
digests=("$digest")

manifest="$(mktemp)"
inspect_err="$(mktemp)"
trap 'rm -f "$manifest" "$inspect_err"' EXIT

# Exit codes:
#   0  tag exists (prints sha256:<hex> on stdout)
#   2  registry explicitly confirmed tag is absent (not found / MANIFEST_UNKNOWN)
#   1  transient or unexpected lookup error (details left in $inspect_err)
resolve_digest() {
  local ref="$1"
  : >"$manifest"
  : >"$inspect_err"
  if ! docker buildx imagetools inspect --raw "$ref" >"$manifest" 2>"$inspect_err"; then
    if grep -Fq "${ref}: not found" "$inspect_err" || grep -Eiq 'MANIFEST_UNKNOWN|manifest unknown' "$inspect_err"; then
      return 2
    fi
    return 1
  fi
  if [[ ! -s "$manifest" ]]; then
    echo "Registry returned an empty manifest for $ref." >"$inspect_err"
    return 1
  fi
  printf 'sha256:%s\n' "$(sha256sum "$manifest" | awk '{print $1}')"
}

inspect_with_retry() {
  local ref="$1" deadline="$((SECONDS + wait_seconds))" status existing
  while true; do
    status=0
    existing="$(resolve_digest "$ref")" || status=$?
    if ((status == 0)); then
      printf '%s\n' "$existing"
      return 0
    elif ((status == 2)); then
      return 2
    fi
    if ((SECONDS >= deadline)); then
      echo "::error::Could not inspect ${ref} before tagging: $(tr '\n' ' ' <"$inspect_err")" >&2
      return 1
    fi
    echo "Transient lookup failure inspecting ${ref}; retrying..." >&2
    sleep "$poll_seconds"
  done
}

candidates_output=""
if [[ "$floating_tags" == true && "$version_tag" != *-* ]]; then
  candidates_output="$(bash "$(dirname "${BASH_SOURCE[0]}")/newer-release.sh" candidates "$plan_unit" "$version_tag")"
fi

# Publish or verify the exact version tag first; it is safe even if newer
# releases exist, and fails closed if already published at a different digest.
version_ref="${refs[0]}"
status=0
existing="$(inspect_with_retry "$version_ref")" || status=$?
if ((status == 0)); then
  if [[ "$existing" != "$digest" ]]; then
    echo "::error::${version_ref} is already published at ${existing}, not ${digest}."
    exit 1
  fi
  echo "${version_ref} is already published at ${digest}."
elif ((status == 2)); then
  echo "Tagging ${version_ref} -> ${digest}"
  docker buildx imagetools create --prefer-index=false --tag "$version_ref" "${feature}@${digest}"
else
  exit 1
fi

if [[ "$floating_tags" == true && "$version_tag" != *-* ]]; then
  IFS=. read -r major minor _ <<<"$version_tag"
  newer_minor=""
  newer_major=""
  newer_stable=""
  mapfile -t candidates <<<"$candidates_output"
  for cand in "${candidates[@]}"; do
    [[ -n "$cand" ]] || continue
    IFS=. read -r cand_major cand_minor _ <<<"$cand"
    need_check=false
    if [[ -z "$newer_stable" ]]; then
      need_check=true
    elif ((major >= 1)) && [[ -z "$newer_major" && "$cand_major" == "$major" ]]; then
      need_check=true
    elif [[ -z "$newer_minor" && "$cand_major" == "$major" && "$cand_minor" == "$minor" ]]; then
      need_check=true
    fi
    if [[ "$need_check" != true ]]; then
      continue
    fi
    cand_status=0
    inspect_with_retry "${feature}:${cand}" >/dev/null || cand_status=$?
    if ((cand_status == 0)); then
      if [[ -z "$newer_stable" ]]; then
        newer_stable="$cand"
      fi
      if [[ "$cand_major" == "$major" && -z "$newer_major" ]]; then
        newer_major="$cand"
      fi
      if [[ "$cand_major" == "$major" && "$cand_minor" == "$minor" && -z "$newer_minor" ]]; then
        newer_minor="$cand"
      fi
      if [[ -n "$newer_minor" && -n "$newer_stable" ]] && ((major < 1 || ${#newer_major} > 0)); then
        break
      fi
    elif ((cand_status != 2)); then
      exit 1
    fi
  done
  if [[ -n "$newer_minor" ]]; then
    echo "::notice::Skipping floating tag ${feature}:${major}.${minor} for ${version_tag}: newer published release ${newer_minor} exists on GHCR."
  else
    refs+=("$feature:$major.$minor")
    digests+=("$digest")
  fi
  if ((major >= 1)); then
    if [[ -n "$newer_major" ]]; then
      echo "::notice::Skipping floating tag ${feature}:${major} for ${version_tag}: newer published release ${newer_major} exists on GHCR."
    else
      refs+=("$feature:$major")
      digests+=("$digest")
    fi
  fi
  if [[ -n "$newer_stable" ]]; then
    echo "::notice::Skipping floating tags ${feature}:latest and ${collection}:latest for ${version_tag}: newer published release ${newer_stable} exists on GHCR."
  else
    refs+=("$feature:latest" "$collection:latest")
    digests+=("$digest" "$collection_digest")
  fi
fi

# Write each selected floating tag only after the registry confirms that it is
# absent or points elsewhere. An unresolved lookup error fails closed.
for index in "${!refs[@]}"; do
  ((index == 0)) && continue
  ref="${refs[$index]}"
  expected="${digests[$index]}"
  status=0
  existing="$(inspect_with_retry "$ref")" || status=$?
  if ((status == 0)) && [[ "$existing" == "$expected" ]]; then
    echo "${ref} is already published at ${expected}."
    continue
  elif ((status != 0 && status != 2)); then
    exit 1
  fi
  echo "Tagging ${ref} -> ${expected}"
  docker buildx imagetools create --prefer-index=false --tag "$ref" "${ref%:*}@${expected}"
done

deadline=$((SECONDS + wait_seconds))
while true; do
  pending=()
  for index in "${!refs[@]}"; do
    ref="${refs[$index]}"
    status=0
    resolved="$(resolve_digest "$ref")" || status=$?
    if ((status == 2)); then
      pending+=("${ref} (missing)")
    elif ((status != 0)); then
      pending+=("${ref} (lookup error)")
    elif [[ "$resolved" != "${digests[$index]}" ]]; then
      pending+=("${ref} (${resolved})")
    fi
  done
  if ((${#pending[@]} == 0)); then
    echo "Verified that GHCR serves ${refs[*]} at the staged digests."
    exit 0
  fi
  if ((SECONDS >= deadline)); then
    echo "::error::Timed out waiting for GHCR to serve the staged digests: ${pending[*]}."
    exit 1
  fi
  sleep "$poll_seconds"
done
