#!/usr/bin/env bash
# Explicitly starts a paid run. All five models share a results root and budget.
set -euo pipefail
umask 077

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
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

models=(
    google/gemma-4-26b-a4b-it
    google/gemma-4-31b-it
    openai/gpt-oss-20b
    qwen/qwen3-coder-30b-a3b-instruct
    qwen/qwen3-30b-a3b
)
results="${RESULTS_DIR:-results}"
mkdir -p "$results/_batch"
log="$results/_batch/batch_$(date -u +%Y%m%dT%H%M%SZ).log"
exec > >(tee -a "$log") 2>&1
echo "OpenRouter budget: $LLM_BENCH_OPENROUTER_BUDGET USD (0 uses provider limits). Judge billed separately."
for model in "${models[@]}"; do
    printf '\nModel %s · judge %s (%s)\n' "$model" "$LLM_BENCH_JUDGE" "$LLM_BENCH_JUDGE_BACKEND"
    "$root/llm-bench" test "$model" --backend openrouter --results-dir "$results"
done
echo "Completed ${#models[@]} models."
