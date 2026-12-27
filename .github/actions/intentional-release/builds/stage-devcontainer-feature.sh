#!/usr/bin/env bash
# Validates the candidate Dev Container Feature and collection metadata pushed
# by the repository's Feature build action, confirms that each candidate tag on
# ghcr.io resolves to its reported manifest digest, and writes the descriptor
# of both for staging on the draft GitHub Release.
#
# Usage:
#   stage-devcontainer-feature.sh <feature> <collection> <candidate-tag> <digest-file> <collection-digest-file> <output-dir>
#   stage-devcontainer-feature.sh --resolve <feature> <collection> <candidate-tag> <output-dir>
set -euo pipefail

resolve_only=false
if [[ "${1:-}" == --resolve ]]; then
  resolve_only=true
  shift
fi

feature="${1:?the Feature reference is required}"
collection="${2:?the collection reference is required}"
candidate_tag="${3:?the candidate tag is required}"
if [[ "$resolve_only" == true ]]; then
  digest_file=""
  collection_digest_file=""
  output_dir="${4:?the output directory is required}"
else
  digest_file="${4:?the Feature digest file path is required}"
  collection_digest_file="${5:?the collection digest file path is required}"
  output_dir="${6:?the output directory is required}"
fi

manifest="$(mktemp)"
trap 'rm -f "$manifest"' EXIT

# Prints the resolved digest, checking it against the reported digest file when given.
verified_digest() {
  local ref="$1:$candidate_tag" file="$2" digest="" resolved
  if [[ -n "$file" ]]; then
    if [[ ! -f "$file" ]]; then
      echo "::error::The Feature build action did not write the digest file $file." >&2
      return 1
    fi
    digest="$(tr -d '[:space:]' <"$file")"
    if [[ ! "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
      echo "::error::Expected a sha256:<64-hex> digest in $file, got '$digest'." >&2
      return 1
    fi
  fi
  if ! docker buildx imagetools inspect --raw "$ref" >"$manifest"; then
    echo "::error::Could not inspect $ref on ghcr.io." >&2
    return 1
  fi
  if [[ ! -s "$manifest" ]]; then
    echo "::error::$ref returned an empty manifest." >&2
    return 1
  fi
  resolved="sha256:$(sha256sum "$manifest" | awk '{print $1}')"
  if [[ -n "$digest" && "$resolved" != "$digest" ]]; then
    echo "::error::$ref resolved to $resolved on ghcr.io, not the reported digest $digest." >&2
    return 1
  fi
  # docker buildx imagetools create reads the config as JSON, so it cannot tag
  # an artifact with an empty one, such as oras pushes from /dev/null. Refuse
  # it here, before any target publishes.
  if jq -e '.config.size == 0' "$manifest" >/dev/null; then
    echo "::error::$ref has an empty config, which cannot be tagged at publish. Push {} as its config, as the Dev Container CLI does." >&2
    return 1
  fi
  printf '%s\n' "$resolved"
}

digest="$(verified_digest "$feature" "$digest_file")"
collection_digest="$(verified_digest "$collection" "$collection_digest_file")"

mkdir -p "$output_dir"
jq --null-input \
  --arg feature "$feature" \
  --arg collection "$collection" \
  --arg candidate_tag "$candidate_tag" \
  --arg digest "$digest" \
  --arg collection_digest "$collection_digest" \
  '{feature: $feature, collection: $collection, candidate_tag: $candidate_tag, digest: $digest, collection_digest: $collection_digest}' \
  >"$output_dir/intentional-release-devcontainer-feature.json"

if [[ "$resolve_only" == true ]]; then
  echo "Resolved ${feature}:${candidate_tag} at $digest and ${collection}:${candidate_tag} at $collection_digest."
else
  echo "Verified ${feature}:${candidate_tag} at $digest and ${collection}:${candidate_tag} at $collection_digest."
fi
