# LLM Bench CLI

Primary command: **`llm-bench`**

```bash
./llm-bench --help
./llm-bench <command> --help
```

After `pip install -e .` the same binary is on `PATH` as `llm-bench`.

## Commands

| Command | Purpose |
|---------|---------|
| `test` | Run the professional suite against a model |
| `judge` | Re-judge existing results with another judge model |
| `compare` | Diff two `benchmark.json` files |
| `smoke` | Offline validators + scoring (no live model) |

### test

```bash
./llm-bench test MODEL
./llm-bench test MODEL --judge JUDGE
./llm-bench test MODEL --no-judge
./llm-bench test MODEL --smoke          # live connectivity only; does not update scores
./llm-bench test MODEL --backend ollama # ollama | openai | vllm | lmstudio | openrouter
./llm-bench test MODEL --allow-same-family-judge

# Recommended: local DUT + strong OpenRouter judge
./scripts/with-secrets.sh ./llm-bench test MODEL \
  --judge anthropic/claude-sonnet-4.6 \
  --judge-backend openrouter
```

Useful flags: `--workers`, `--timeout`, `--retries`, `--tests PATH`, `--results-dir DIR`, `--log-json`, `--base-url URL`, `--judge-backend`, `--judge-base-url`.

Or via Make:

```bash
make benchmark MODEL=gemma4:26b-a4b-it-q4_K_M \
  JUDGE=anthropic/claude-sonnet-4.6 JUDGE_BACKEND=openrouter
```

### Choosing a judge

Knowledge tasks (`validator: none`) are scored by an LLM judge. For comparable
runs, use a **strong cross-family** model — typically via OpenRouter with a
separate `--judge-backend` so the DUT can stay on Ollama / vLLM / LM Studio.

**Local judges:** only if you have a powerful model and are confident it can
apply a calibration rubric (not a small coder). Weak local judges distort
Knowledge and make Final scores hard to trust. Prefer OpenRouter (or another
frontier API) when publishing numbers.

Env vars: `LLM_BENCH_JUDGE`, `LLM_BENCH_JUDGE_BACKEND`, `LLM_BENCH_JUDGE_BASE_URL`,
`LLM_BENCH_JUDGE_API_KEY` (falls back to `LLM_BENCH_API_KEY` / `OPENAI_API_KEY`).

### judge

```bash
./llm-bench judge TESTED_MODEL JUDGE_MODEL
./scripts/with-secrets.sh ./llm-bench judge TESTED_MODEL anthropic/claude-sonnet-4.6 \
  --judge-backend openrouter
```

### compare

```bash
./llm-bench compare results/model_a/benchmark.json results/model_b/benchmark.json
```

### smoke

```bash
./llm-bench smoke
# or
./scripts/smoke_test.sh
```

## Environment

See [README](../README.md#requirements) for `LLM_BENCH_*`, `OLLAMA_HOST`, and `TF_PLUGIN_CACHE_DIR`.

## Related

- Scoring rules and trust notes: [SCORING_AUDIT.md](SCORING_AUDIT.md)
- Toolchain install: `./install_deps.sh --check`
