# Contributing to LLM Bench

Thanks for helping improve an objective-first benchmark for DevOps / SRE tasks.

Please read [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before participating.

## Development setup

```bash
git clone https://github.com/glebvmx/llm-bench.git
cd llm-bench
./install_deps.sh --check
make test
```

Optional: `pip install -e .` so `llm-bench` is on your `PATH`.

## How to add a new benchmark test

1. Edit [`tests.json`](tests.json) (professional suite only).
2. Add an object with:
   - `name` — unique snake_case id
   - `category` — e.g. `go`, `kubernetes`, `terraform`, `ansible`, `sre`, `devops`, `reasoning`
   - `validator` — `go` | `terraform` | `kubernetes` | `ansible` | `none`
   - `prompt` — clear task for the model
3. Artifact tests (`go` / `terraform` / `kubernetes` / `ansible`) must ask for a single fenced code block the validator can extract.
4. Text / knowledge tests use `"validator": "none"` and are scored by the LLM judge only.
5. Do **not** reintroduce excluded names (`hello`, `kindzadza`, `connectivity`) into rated scores.
6. Run offline smoke and unit tests:

```bash
make test
./llm-bench smoke
```

Connectivity probes belong in [`smoke_tests.json`](smoke_tests.json), not in the scored suite.

## How to add a validator

1. Implement a class under `benchmark/validators/` with a `validate(response: str) -> ValidationResult` method.
2. Register it in [`benchmark/validators/registry.py`](benchmark/validators/registry.py).
3. If the validator needs an external binary, declare it in [`benchmark/core/toolchain.py`](benchmark/core/toolchain.py) so missing tools abort the run (no silent PASS / N/A).
4. Prefer real tools (`gofmt`, `terraform validate`, `kubeconform`, `ansible-lint`) over regex heuristics.
5. Add unit tests under `tests/` covering PASS, FAIL, and adversarial responses.
6. Keep validators deterministic and offline when possible.

Do **not** call the judge from artifact validators. Judge is only for `validator: none`.

## How to add a model / backend

Backends live in `benchmark/backends/`:

| Backend | Notes |
|---------|--------|
| `ollama` | Default local OpenAI-style generate API |
| `openai` / `vllm` / `lmstudio` / `openrouter` | OpenAI-compatible chat completions |

To support a new OpenAI-compatible endpoint, usually you only need:

```bash
./llm-bench test MODEL --backend openai --base-url http://127.0.0.1:PORT/v1
```

For judge-only remote backends (recommended for comparable Knowledge scores):

```bash
./scripts/with-secrets.sh ./llm-bench test LOCAL_MODEL \
  --judge anthropic/claude-sonnet-4.6 \
  --judge-backend openrouter
```

A local judge is fine only if the model is strong and you trust its rubrics;
small coding models should not be used as judges. Document any new env vars in
the README and [docs/CLI.md](docs/CLI.md).

## Coding style

- Python **3.11+**, type hints encouraged
- Prefer small, focused modules; match existing package layout
- No drive-by refactors, scoring changes, or validator behavior changes unless that is the PR goal
- Format with `black`; lint with `ruff` when available
- Unit tests with `unittest` / `pytest` under `tests/`
- Keep secrets out of commits (`secrets/`, `.env`, `age.key`)

```bash
make lint
make test
```

## Pull requests

1. Fork and create a feature branch
2. Keep PRs focused (one concern per PR)
3. Update docs / CHANGELOG when user-visible behavior changes
4. Fill out the PR template
5. Ensure CI is green

## Questions

Open a GitHub Discussion or Issue. For security reports, see [SECURITY.md](SECURITY.md).
