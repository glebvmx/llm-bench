#!/usr/bin/env bash
# LLM Bench — offline smoke: validators + scoring (no live model).
# For live model connectivity: ./llm-bench test MODEL --smoke
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
exec "$ROOT/llm-bench" smoke "$@"
