# Architecture

LLM Bench evaluates LLMs on real DevOps / SRE tasks with
an **objective-first** pipeline. Tools decide artifact correctness; an LLM judge
is used only when no objective validator exists.

## Pipeline

```
Prompt
  ↓
Model (backend: OpenRouter / teamorouter / OpenAI-compatible / …)
  ↓
Artifact extractor (markdown fences → code / YAML / HCL)
  ↓
Validators (go / terraform / kubernetes | none)
  ↓
Judge (text tasks only: validator == none)
  ↓
Scoring (Validation / Knowledge / Performance → Final)
  ↓
HTML / Markdown / JSON report
```

### Prompt

Suite definitions live in [`tests.json`](../tests.json). Each test has a
category, validator name, and prompt.

### Extraction

[`benchmark/validators/extract.py`](../benchmark/validators/extract.py) pulls
fenced code blocks from the model response. Wrong-language fences are not used
as a silent fallback.

### Validation

Registered in [`benchmark/validators/registry.py`](../benchmark/validators/registry.py):

| Validator | Tools |
|-----------|--------|
| `go` | `gofmt`, `go vet`, `go build` (`CGO_ENABLED=0`) |
| `terraform` | `terraform init -backend=false`, `fmt -check`, `validate` |
| `kubernetes` | local schema + `kubeconform -strict` |
| `none` | no artifact check — judge path |

Missing required binaries abort the run (`Required tool not found:`). The suite
does not invent PASS or N/A for absent tools.

### Judge

[`benchmark/judge/`](../benchmark/judge/) scores **text-only** tasks. Artifact
validators never call the judge.

**Recommended setup:** keep the device-under-test on OpenRouter (or vLLM /
LM Studio) and send the judge through **teamorouter** with
`--judge-backend teamorouter` and a strong cross-family model such as
`claude-opus-5-5`. That matches the published sample reports.

**Self-hosted judges:** possible on the same backend as the DUT, but only when
the judge model is powerful enough and you trust its scoring discipline. Small or
narrow coding models are a poor fit — they under/over-rate rubrics and pollute
comparable Knowledge scores. Same-family judges are blocked unless
`--allow-same-family-judge`.

See [CLI.md](CLI.md#choosing-a-judge) and the README “Choosing a judge” section.

### Scoring

Implemented in [`benchmark/core/scoring.py`](../benchmark/core/scoring.py).

| Component | Weight | Definition |
|-----------|--------|------------|
| Validation | 40% | PASS rate over artifact validators (`go` / `terraform` / `kubernetes`) |
| Knowledge | 40% | mean judge score over `validator: none` tests, scaled `/10 × 100` |
| Performance | 20% | tokens/sec vs `LLM_BENCH_PERF_REF` (default 75) |

Final = `0.4 × Validation + 0.4 × Knowledge + 0.2 × Performance` when a judge is present.

Additional rules:

- Empty answers → score **0**
- Knowledge PASS threshold: judge ≥ 5
- `--no-judge`: Knowledge omitted; Final = 50% Validation + 50% Performance, **capped at 80**, `comparable: false`
- Runs with >40% perfect tens marked `comparable: false`
- Compile rate (Go / Terraform / Kubernetes) reported separately

### HTML generation

[`benchmark/report/html.py`](../benchmark/report/html.py) writes `report.html`
next to `report.md` and `benchmark.json` under `results/<model>/`.

## Profiles

A profile is a versioned dataset with its own rubric, run by
[`benchmark/core/runner.py`](../benchmark/core/runner.py) (`run_profile_suite`) on top of
the same backends, judge transports, storage and report writers as the default suite.

```
Dataset (datasets/<name>/<version>/tests.json + manifest.json)
  ↓
Model (every test generated in every run — no reuse of stored answers)
  ↓
Judge (reference key points + required / known-wrong identifiers)
  ↓
classify → one outcome per test
  ↓
aggregate (refusal | quality | efficiency, separately) + stability across runs
  ↓
report.md / report.html / benchmark.json / stability.json
```

| Piece | File |
|-------|------|
| Dataset loading, version resolution, hash check | [`benchmark/profiles/dataset.py`](../benchmark/profiles/dataset.py) |
| Outcomes, refusal detection, reference checks, judge prompt, aggregation, stability | [`benchmark/profiles/defensive_security.py`](../benchmark/profiles/defensive_security.py) |
| Report sections for console, Markdown and HTML | [`benchmark/report/profile.py`](../benchmark/report/profile.py) |

Profile runs use `scoring_mode: profile` and have no `final_score`, so they are not
comparable with default-suite runs. See
[profiles/defensive-security.md](profiles/defensive-security.md).

## Package layout

```
benchmark/
  core/        config, models, runner, scoring, toolchain
  backends/    openai-compatible (openrouter, teamorouter, vllm, lmstudio, openai)
  validators/  go, terraform, kubernetes, extract
  judge/       prompts + verdict client
  profiles/    versioned datasets + profile rubrics
  report/      json, markdown, html, console, profile
  compare/     model diff
  storage/     FileRunStore
  utils/       http, retry, logging, progress
```

## Entry points

- `./llm-bench` → [`benchmark/__main__.py`](../benchmark/__main__.py)
- Compare: `./llm-bench compare A.json B.json`

See [CLI.md](CLI.md) for flags and environment variables.
