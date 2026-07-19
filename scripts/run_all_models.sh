#!/usr/bin/env bash
# LLM Bench — run full suite for all unique local models with cross-family judges.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
export PYTHONPATH="$ROOT${PYTHONPATH:+:$PYTHONPATH}"
export LLM_BENCH_TIMEOUT="${LLM_BENCH_TIMEOUT:-600}"
export LLM_BENCH_WORKERS=1

LOG_DIR="$ROOT/results/_batch"
mkdir -p "$LOG_DIR"
SUMMARY="$LOG_DIR/batch_$(date +%Y%m%d_%H%M%S).log"
exec > >(tee -a "$SUMMARY") 2>&1

echo "=== Batch start $(date) ==="

# model|judge  (cross-family)
PAIRS=(
  "qwen3:30b|gemma4:26b-a4b-it-q4_K_M"
  "qwen2.5-coder:14b|gemma4:26b-a4b-it-q4_K_M"
  "qwen2.5-coder:7b|gemma4:26b-a4b-it-q4_K_M"
  "gemma4:26b-a4b-it-q4_K_M|qwen2.5-coder:14b"
  "huihui_ai/gemma-4-abliterated:26b|qwen2.5-coder:14b"
  "huihui_ai/huihui-moe:23b|qwen2.5-coder:14b"
  "huihui_ai/huihui-moe-abliterated:24b|qwen2.5-coder:14b"
)

FAILED=0
for pair in "${PAIRS[@]}"; do
  model="${pair%%|*}"
  judge="${pair##*|}"
  echo
  echo "######## $(date) MODEL=$model JUDGE=$judge ########"
  if "$ROOT/llm-bench" test "$model" --judge "$judge"; then
    echo "OK $model"
  else
    echo "FAIL $model"
    FAILED=$((FAILED + 1))
  fi
done

echo
echo "=== Batch done $(date) failed=$FAILED ==="
exit "$FAILED"
