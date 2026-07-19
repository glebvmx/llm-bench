#!/usr/bin/env bash
# Decrypt secrets/llm-bench.env with sops/age and run a command with those env vars.
# Usage: ./scripts/with-secrets.sh ./llm-bench test MODEL --backend openai ...
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SECRETS_FILE="${LLM_BENCH_SECRETS_FILE:-$ROOT/secrets/llm-bench.env}"
export SOPS_AGE_KEY_FILE="${SOPS_AGE_KEY_FILE:-$HOME/age.key}"

if [[ $# -lt 1 ]]; then
  echo "usage: $0 COMMAND [ARGS...]" >&2
  exit 2
fi

if [[ ! -f "$SOPS_AGE_KEY_FILE" ]]; then
  echo "error: age key not found: $SOPS_AGE_KEY_FILE" >&2
  exit 1
fi

if [[ ! -f "$SECRETS_FILE" ]]; then
  echo "error: secrets file not found: $SECRETS_FILE" >&2
  exit 1
fi

if ! command -v sops >/dev/null 2>&1; then
  echo "error: sops not found on PATH" >&2
  exit 1
fi

while IFS= read -r line || [[ -n "$line" ]]; do
  # skip blank lines and comments
  [[ -z "$line" || "$line" =~ ^[[:space:]]*# ]] && continue
  # KEY=VALUE (VALUE may contain =)
  if [[ "$line" =~ ^([A-Za-z_][A-Za-z0-9_]*)=(.*)$ ]]; then
    export "${BASH_REMATCH[1]}=${BASH_REMATCH[2]}"
  fi
done < <(sops -d "$SECRETS_FILE")

exec "$@"
