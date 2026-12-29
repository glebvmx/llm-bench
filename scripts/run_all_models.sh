#!/usr/bin/env bash
# A paid run shares one results root and generation budget across the batch.
set -euo pipefail
umask 077

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
# The paper cites DeepSeek's July checkpoint. The shorter ID selects 0423.
moe_models=(
    qwen/qwen3.6-35b-a3b
    deepseek/deepseek-v4-flash-0731
    z-ai/glm-5.2
)
models=(
    google/gemma-4-26b-a4b-it
    google/gemma-4-31b-it
    openai/gpt-oss-20b
    qwen/qwen3-coder-30b-a3b-instruct
    qwen/qwen3-30b-a3b
    "${moe_models[@]}"
)
if [[ "${1:-}" == --moe ]]; then
    models=("${moe_models[@]}")
    shift
fi
if [[ $# == 1 && "$1" == --list ]]; then
    printf '%s\n' "${models[@]}"
    exit 0
fi
if [[ $# != 0 ]]; then
    echo 'Usage: scripts/run_all_models.sh [--moe] [--list]' >&2
    exit 2
fi

: "${LLM_BENCH_API_KEY:?Provide the OpenRouter generation credential}"
export LLM_BENCH_JUDGE_BACKEND="${LLM_BENCH_JUDGE_BACKEND:-teamorouter}"
export LLM_BENCH_JUDGE="${LLM_BENCH_JUDGE:-claude-opus-5-6}"
if [[ "$LLM_BENCH_JUDGE_BACKEND" == teamorouter && -z "${LLM_BENCH_JUDGE_API_KEY:-}" ]]; then
    : "${TEAMOROUTER_API_KEY:?Provide the TeamoRouter judge credential}"
fi

export LLM_BENCH_TIMEOUT="${LLM_BENCH_TIMEOUT:-600}"
export LLM_BENCH_WORKERS=1
export LLM_BENCH_MAX_TOKENS="${LLM_BENCH_MAX_TOKENS:-8192}"
export LLM_BENCH_JUDGE_MAX_TOKENS="${LLM_BENCH_JUDGE_MAX_TOKENS:-8192}"
export LLM_BENCH_OPENROUTER_BUDGET="${LLM_BENCH_OPENROUTER_BUDGET:-10}"

results="${RESULTS_DIR:-results}"
# Resolve the CLI's family and configuration checks for every selected model
# before the first billable request. Provider availability can still change.
options=(--backend openrouter --results-dir "$results")
for model in "${models[@]}"; do
    "$root/llm-bench" test "$model" "${options[@]}" --check-config
done
mkdir -p "$results/_batch"
log="$results/_batch/batch_$(date -u +%Y%m%dT%H%M%SZ).log"
exec > >(tee -a "$log") 2>&1
echo "OpenRouter budget: $LLM_BENCH_OPENROUTER_BUDGET USD (0 uses provider limits). Judge billed separately."
for model in "${models[@]}"; do
    printf '\nModel %s · judge %s (%s)\n' "$model" "$LLM_BENCH_JUDGE" "$LLM_BENCH_JUDGE_BACKEND"
    "$root/llm-bench" test "$model" "${options[@]}"
done
echo "Completed ${#models[@]} models."
