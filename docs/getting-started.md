# Run your first benchmark

[Documentation](README.md) · [CLI reference](CLI.md) · [Troubleshooting](troubleshooting.md)

Start with an offline configuration check. Then choose a
[local model](models.md#local-inference) or run GLM 5.2 with an independent
judge below. The [main suite](benchmark.md#default-suite) evaluates 70 tasks.

## Prepare the CLI

For a source checkout, use Git, Go 1.26.12, Make, Bash and `sha256sum`.
Use a dedicated Linux/amd64 host with Docker for the main suite.
Cloning and fetching dependencies require network access.

```bash
git clone https://github.com/glebvmx/llm-bench.git
cd llm-bench
make build
./llm-bench --version
```

`make build` writes `build/llm-bench` and verifies the checksum recorded
in `build/SHA256SUMS`. For an existing binary, verify the trusted release
checksum before use. The executable embeds both suites and runs without
a Go installation. Substitute its path for `./llm-bench` below. The
sandbox preparation scripts and Make targets live in the checkout.

## Check the setup

Run this in a clean shell without provider keys. It checks the arguments
and embedded dataset, makes no API calls and writes no results.

```bash
./llm-bench test z-ai/glm-5.2 --backend openrouter --no-judge --check-config
```

A successful check exits silently. It does not test Docker, credentials
or model availability.

The main suite builds and runs generated code. Review the
[sandbox requirements](../sandbox/README.md) and [security policy](../SECURITY.md)
before proceeding. The first command downloads pinned dependencies.
The second verifies the local sandbox offline.

```bash
./install_deps.sh
./install_deps.sh --check
```

You can skip Docker for the [security profile](profiles/defensive-security.md#running)
or an entirely text-based custom suite.

## Run the main suite

**This step can incur charges.** A fresh run requests 70 answers and
up to 27 written evaluations before retries. The generator and judge
have separate budgets.

1. Choose a [judge](judges.md) from a different family on a separate
   backend. Set `LLM_BENCH_JUDGE` and `LLM_BENCH_JUDGE_BACKEND` to its ID
   and backend. Check the destination URL for each service. Start with
   `LLM_BENCH_PROFILE` and `LLM_BENCH_RUNS` unset.
2. Have your secret manager supply `LLM_BENCH_API_KEY` and, if needed,
   `LLM_BENCH_JUDGE_API_KEY`. For this example, the OpenRouter key must
   have a dedicated non-resetting cap of USD 10 or less. Check the
   [budget requirements](CLI.md#credentials-and-costs).
3. Keep the same shell and results root for the run and any retries.

```bash
export LLM_BENCH_MAX_TOKENS=8192
export LLM_BENCH_JUDGE_MAX_TOKENS=8192

./llm-bench test z-ai/glm-5.2 --backend openrouter \
  --judge "${LLM_BENCH_JUDGE:?Choose a judge}" \
  --judge-backend "${LLM_BENCH_JUDGE_BACKEND:?Choose a separate backend}" \
  --workers 1 --openrouter-budget 10
```

## Check the result

Open `results/z-ai_glm-5.2/report.html` locally. The report shows task
outcomes, validation logs and written grades. In `benchmark.json`, read
`comparable` and `notes` before quoting the score. The CLI can complete
with missing evaluations.

- [Read the report](reports.md) and inspect the [score formula](architecture.md#scoring).
- [Retry only missing work](CLI.md#retry-missing-evaluations) if a service failed.
- [Run several models](models.md#batch-selection) with the same judge.
