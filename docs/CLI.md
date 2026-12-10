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

### test

```bash
./llm-bench test MODEL
./llm-bench test MODEL --judge JUDGE
./llm-bench test MODEL --no-judge
./llm-bench test MODEL --backend openrouter # openai | vllm | lmstudio | openrouter | teamorouter
./llm-bench test MODEL --allow-same-family-judge
./llm-bench test MODEL --fresh # ignore stored answers and verdicts, generate every test again

# Recommended: OpenRouter DUT + strong cross-family judge on teamorouter
./llm-bench test MODEL --backend openrouter \
  --judge claude-opus-5-5 \
  --judge-backend teamorouter
```

Useful flags: `--workers`, `--timeout`, `--retries`, `--tests PATH`, `--results-dir DIR`, `--log-json`, `--base-url URL`, `--judge-backend`, `--judge-base-url`, `--fresh`, `--profile NAME`, `--runs N`.

By default a test whose answer is already stored is not sent to the model again: a knowledge test with an unchanged prompt and a stored verdict is reused as-is, an objective test keeps its answer and is validated again. Only tests without a stored answer, with a changed prompt, or with a failed generation are generated. `--fresh` turns this off.

Or via Make:

```bash
make benchmark MODEL=google/gemma-4-26b-a4b-it \
  JUDGE=claude-opus-5-5 JUDGE_BACKEND=teamorouter
```

### Profiles

```bash
./llm-bench test MODEL --profile defensive-security \
  --judge claude-opus-5-5 --judge-backend teamorouter
./llm-bench test MODEL --profile defensive-security@1.0.0 --runs 3 --judge JUDGE
./llm-bench test MODEL --profile ./datasets/defensive-security/1.0.0 --judge JUDGE
```

`--profile` accepts a dataset name (latest version), `name@version`, or a dataset
directory. The dataset is verified against `tests_sha256` in its manifest before the run,
and its name, version and hash are stored in `benchmark.json`. A profile run needs a
judge model, never reuses stored answers, and reports refusal, quality and efficiency
metrics separately instead of a final score.

`--runs N` repeats the whole dataset N times. For multiple repeats, `stability.json`
records per-run aggregates, the mean, standard deviation, minimum and maximum of the
headline metrics, and per-test outcomes. The `evaluation` counts cover all repeats.
An `INFRA_ERROR` in any repeat marks the series incomplete.

Profile: [profiles/defensive-security.md](profiles/defensive-security.md).

### Choosing a judge

Knowledge tasks (`validator: none`) are scored by an LLM judge. For comparable
runs, use a **strong cross-family** model. Set a separate `--judge-backend`
when the model under test and the judge use different endpoints.
TeamoRouter model ids have no vendor prefix and swap dots for hyphens
(`claude-opus-5-5`).

**Local judges:** only if you have a powerful model and are confident it can
apply a calibration rubric (not a small coder). Weak local judges distort
Knowledge and make Final scores hard to trust. Prefer OpenRouter (or another
frontier API) when publishing numbers.

Env vars: `LLM_BENCH_JUDGE`, `LLM_BENCH_JUDGE_BACKEND`, `LLM_BENCH_JUDGE_BASE_URL`,
`LLM_BENCH_JUDGE_API_KEY` (falls back to `TEAMOROUTER_API_KEY` when the judge backend is
`teamorouter`, then to `LLM_BENCH_API_KEY` / `OPENAI_API_KEY`),
`LLM_BENCH_JUDGE_MAX_TOKENS` (caps the judge output; the judge thinks before answering,
so keep it well above the DUT budget).

### Model backends

Use the model ID and backend name for each endpoint. The quick start uses
`MODEL_BACKEND` and `JUDGE_BACKEND` as shell variables for those backend names.

| Backend | Default base URL |
|---------|------------------|
| `openrouter` | `https://openrouter.ai/api/v1` |
| `teamorouter` | `https://api.teamorouter.com/v1` |
| `openai` / `vllm` | `http://127.0.0.1:8000/v1` |
| `lmstudio` | `http://127.0.0.1:1234/v1` |

Override these URLs with `--base-url` and `--judge-base-url`. Set
`LLM_BENCH_API_KEY` for the model endpoint and `LLM_BENCH_JUDGE_API_KEY` for a
separate judge endpoint, when authentication is required.

For local models, use `--backend vllm` for vLLM or `--backend lmstudio` for
LM Studio. For Ollama, use `--backend openai` and point it at Ollama's compatible
endpoint. Set `MODEL` to a model tag installed on your Ollama server.
[Ollama API compatibility](https://docs.ollama.com/api/openai-compatibility)

```bash
./llm-bench test "$MODEL" --backend openai \
  --base-url http://127.0.0.1:11434/v1 --no-judge
```

### judge

```bash
./llm-bench judge TESTED_MODEL JUDGE_MODEL
./llm-bench judge TESTED_MODEL claude-opus-5-5 \
  --judge-backend teamorouter
./llm-bench judge TESTED_MODEL claude-opus-5-5 \
  --judge-backend teamorouter --force # also re-judge tests that already have a verdict
```

Without `--force`, a knowledge test that already has a stored verdict keeps it and only gaps are judged.

### compare

```bash
./llm-bench compare results/model_a/benchmark.json results/model_b/benchmark.json
```

For two matching profiles, the comparison shows PASS rates with their spread across
repeats and evaluated and planned counts. Other profile metrics describe the first
repeat. The command flags incomplete evaluations and differences in run kind or
dataset content. Only comparable default-suite runs produce an overall winner.

## Environment

See [README](../README.md#requirements) for `LLM_BENCH_*` and `TF_PLUGIN_CACHE_DIR`.

Profile and reproducibility variables: `LLM_BENCH_PROFILE`, `LLM_BENCH_RUNS`,
`LLM_BENCH_TEMPERATURE`, `LLM_BENCH_SEED`, `LLM_BENCH_PRICE_IN`, `LLM_BENCH_PRICE_OUT`,
`LLM_BENCH_JUDGE_PRICE_IN`, `LLM_BENCH_JUDGE_PRICE_OUT`.

## Related

- Architecture and scoring rules: [architecture.md](architecture.md)
- Toolchain install: `./install_deps.sh --check`
