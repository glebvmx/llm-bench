# Choose and verify a judge

[Documentation](README.md) · [CLI options](CLI.md#choosing-a-judge) · [Scoring](architecture.md#scoring)

In the main suite, tools check 43 artifacts. The judge grades the other
27 answers on a 0–10 scale. A grade of at least 5 passes. The
[security profile](profiles/defensive-security.md) uses a separate rubric
and requires a judge for every task.

## Select an independent model

Pick a model from a different family than the generator. For a batch,
check every selected family. The CLI rejects identical model IDs. The
`--allow-same-family-judge` exception permits a different model from
the same family but excludes the run from ranking.

For example, the December 2026 comparison used Claude Opus 5.6 as the
judge. Use the exact model ID your chosen endpoint serves. Keep the
judge, backend, URL, output limit, temperature, seed and rubric fixed
across models. Choose an output limit large enough for the full JSON
verdict. A truncated verdict can leave an evaluation missing.

## Configure the endpoint

Set `LLM_BENCH_JUDGE` to the judge model ID and
`LLM_BENCH_JUDGE_BACKEND` to a [supported backend](CLI.md#model-backends).
For a custom API base, also set `LLM_BENCH_JUDGE_BASE_URL`. Supply
`LLM_BENCH_JUDGE_API_KEY` through a secret manager when the endpoint
requires authentication. Check the judge's spending limit separately.

This example uses an OpenAI-compatible judge on a second local port.
Use a clean shell with no hosted credentials. Set `LOCAL_MODEL_ID`,
`LOCAL_BASE` and `LLM_BENCH_JUDGE` to the generator ID, generator API
base and judge ID from your [local servers](models.md#local-inference).

```bash
export LLM_BENCH_JUDGE_BACKEND=openai
export LLM_BENCH_JUDGE_BASE_URL=http://127.0.0.1:8001/v1

./llm-bench test "${LOCAL_MODEL_ID:?Select a generator}" \
  --backend openai --base-url "${LOCAL_BASE:?Set the generator API base}" \
  --judge "${LLM_BENCH_JUDGE:?Select a judge}" --results-dir results-local \
  --check-config
```

The offline check catches incompatible flags, dataset errors and
recognized family conflicts. It cannot verify the model catalog or
the judge's ability to return structured responses. Remove
`--check-config` to run the suite after [sandbox setup](../sandbox/README.md).

## Regrade saved answers

Use `judge` when you already have main-suite answers and want to evaluate
the written ones. It reads the existing tool outcomes without rerunning
the generator or the validators. Judge calls can incur charges.

For a saved GLM 5.2 run under `results/`, configure the judge as above
and run the following command. Keep any custom `--tests` and
`--results-dir` options from the original run.

```bash
./llm-bench judge z-ai/glm-5.2 "${LLM_BENCH_JUDGE:?Select a judge}" \
  --judge-backend "${LLM_BENCH_JUDGE_BACKEND:?Choose a backend}" \
  --results-dir results
```

- **Same judge and settings.** The CLI reuses matching verdicts and
  requests missing ones.
- **New judge or settings.** Preserve the original report and task files
  privately if you need both versions. Add `--force` to replace existing
  verdicts. A failed judge call during regrading leaves previous verdicts
  in place.
- **Missing or stale answers.** Regrading needs a consistent set of
  answers. See [recovery options](troubleshooting.md#missing-results).

To recover gaps under the original judge, including in profiles, use
[`test --retry-missing`](CLI.md#retry-missing-evaluations) with the
original command. Use [comparison warnings](reports.md#compare-two-runs)
to check whether two series can share a ranking.
