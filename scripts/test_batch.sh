#!/usr/bin/env bash
# Exercise the paid batch entry points with a recorder in place of the CLI.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir "$work/scripts"
cp "$root/Makefile" "$work"
cp "$root/scripts/run_all_models.sh" "$work/scripts"
cd "$work"
cat > llm-bench <<'STUB'
#!/usr/bin/env bash
set -eu
if [[ "${7:-}" == --check-config ]]; then
    [[ "$2" != "${FAIL_MODEL:-}" ]] || exit 2
    printf '%s\n' "$2" >> checked
    exit 0
fi
[[ $# == 6 && $1 == test && $3 == --backend && $4 == openrouter ]]
[[ $5 == --results-dir && $6 == 'shared results' ]]
[[ $LLM_BENCH_WORKERS == 1 && $LLM_BENCH_OPENROUTER_BUDGET == 10 ]]
[[ $LLM_BENCH_JUDGE == claude-opus-5-6 && $LLM_BENCH_JUDGE_BACKEND == teamorouter ]]
printf '%s\n' "$2" >> calls
STUB
chmod +x llm-bench
batch=./scripts/run_all_models.sh
env -i PATH="$PATH" "$batch" --list > all
env -i PATH="$PATH" "$batch" --moe --list > selected
[[ $(sort -u all | wc -l) == 8 && $(wc -l < all) == 8 ]]
diff -u selected - <<'EXPECTED'
qwen/qwen3.6-35b-a3b
deepseek/deepseek-v4-flash-0731
z-ai/glm-5.2
EXPECTED
[[ $(grep -Fxc -f selected all) == 3 ]]
[[ ! -e calls && ! -e results ]]
offline() {
    env -i PATH="$PATH" LLM_BENCH_API_KEY=fixture TEAMOROUTER_API_KEY=fixture \
        RESULTS_DIR='shared results' "$@"
}
if offline "$batch" --unknown >/dev/null 2>&1; then exit 1; fi
[[ ! -e calls ]]
if offline FAIL_MODEL=z-ai/glm-5.2 make -s benchmark-moe >/dev/null 2>&1; then exit 1; fi
[[ ! -e calls && ! -e 'shared results' ]]
: > checked
offline make -s benchmark-moe >/dev/null
diff -u selected checked
diff -u selected calls
: > calls
: > checked
offline make -s benchmark-all >/dev/null
diff -u all checked
diff -u all calls
