#!/usr/bin/env bash
# LLM Bench — run the full suite for every OpenRouter-hosted model with a cross-family judge.
#
# Requires:
#   LLM_BENCH_API_KEY   OpenRouter key (models under test)
#   TEAMOROUTER_API_KEY teamorouter key (judge)
# Usage: LLM_BENCH_API_KEY=sk-or-... TEAMOROUTER_API_KEY=sk-teamo-... ./scripts/run_all_models.sh
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
export PYTHONPATH="$ROOT${PYTHONPATH:+:$PYTHONPATH}"
export LLM_BENCH_TIMEOUT="${LLM_BENCH_TIMEOUT:-600}"
export LLM_BENCH_WORKERS=1
export LLM_BENCH_MAX_TOKENS="${LLM_BENCH_MAX_TOKENS:-4096}"
# The judge thinks before answering, so it needs a larger output budget than the DUT
export LLM_BENCH_JUDGE_MAX_TOKENS="${LLM_BENCH_JUDGE_MAX_TOKENS:-8192}"

: "${LLM_BENCH_API_KEY:?Set LLM_BENCH_API_KEY to your OpenRouter key}"
: "${TEAMOROUTER_API_KEY:?Set TEAMOROUTER_API_KEY to your teamorouter key (judge)}"

JUDGE="${LLM_BENCH_JUDGE:-claude-opus-5-5}"
JUDGE_BACKEND="${LLM_BENCH_JUDGE_BACKEND:-teamorouter}"

LOG_DIR="$ROOT/results/_batch"
mkdir -p "$LOG_DIR"
SUMMARY="$LOG_DIR/batch_$(date +%Y%m%d_%H%M%S).log"
exec > >(tee -a "$SUMMARY") 2>&1

echo "=== Batch start $(date) ==="

MODELS=(
  "google/gemma-4-26b-a4b-it"
  "google/gemma-4-31b-it"
  "openai/gpt-oss-20b"
  "qwen/qwen3-coder-30b-a3b-instruct"
  "qwen/qwen3-30b-a3b"
)

FAILED=0
for model in "${MODELS[@]}"; do
  echo
  echo "######## $(date) MODEL=$model JUDGE=$JUDGE JUDGE_BACKEND=$JUDGE_BACKEND ########"
  if "$ROOT/llm-bench" test "$model" \
      --backend openrouter \
      --judge "$JUDGE" \
      --judge-backend "$JUDGE_BACKEND"; then
    echo "OK $model"
  else
    echo "FAIL $model"
    FAILED=$((FAILED + 1))
  fi
done

echo
echo "=== Batch done $(date) failed=$FAILED ==="
exit "$FAILED"
