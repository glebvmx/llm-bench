# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Benchmark workflow (`.github/workflows/benchmark.yml`): manual dispatch only, so OpenRouter credit is
  spent only when a run is started by hand. Inputs:
  - `mode`: `run` generates answers and judges them, `judge-only` re-judges the answers stored as
    artifacts by the last successful run (no generation, judge calls only)
  - `models`: exact model ids, comma-separated, empty = all; an unknown id fails the `plan` job
    with the list of available models
  - `judge`: cross-family judge model
- Suite expanded from 14 to 70 tests: 43 objective (go / kubernetes / terraform validators)
  and 27 knowledge tests scored by the judge
- `make benchmark-all` runs the suite for every configured OpenRouter model
- `LLM_BENCH_MAX_TOKENS` / `LLM_BENCH_JUDGE_MAX_TOKENS` cap the requested output length,
  so a small OpenRouter credit limit no longer fails with HTTP 402
- `teamorouter` backend (`https://api.teamorouter.com/v1`): `--judge-backend teamorouter` with
  `TEAMOROUTER_API_KEY`, judge model `claude-opus-5-5` — 69% cheaper than the same model on OpenRouter
- The judge backend now actually sends `LLM_BENCH_JUDGE_MAX_TOKENS`; before, the cap was read from
  the environment but never passed to the judge client

### Changed

- `scripts/run_all_models.sh` targets the OpenRouter-hosted models and uses `--backend openrouter`
- Secrets are read from `LLM_BENCH_API_KEY` in the environment or from GitHub Actions secrets

### Removed

- `sops`/`age` secret wrapping: `scripts/with-secrets.sh`, `secrets/llm-bench.env.example`
  and `.sops.yaml.example`
- Root `openrouter` notes file (superseded by `docs/`)
- Ansible support: the `ansible` validator, its 12 tests (11 validated + 1 knowledge), the scoring
  bucket, the toolchain requirement and the CI install steps
- Legacy compatibility code: `EXCLUDED_TEST_NAMES`, the removed-test filter in `load_tests`
  and the legacy drop in `compare`

## [2.3.0] - 2026-07-19

### Added

- GitHub Pages workflow publishing `examples/` (sample HTML report)
- `examples/index.html` redirect to the sample report
- Docs section on choosing a judge (OpenRouter vs local)

### Changed

- Docs recommend OpenRouter (`--judge-backend openrouter`) for the Knowledge judge
- Documented that a local judge needs a powerful, trusted model — not a small coder
- `make benchmark` accepts `JUDGE_BACKEND=openrouter` and loads secrets via `with-secrets.sh`
- README sample report link points at GitHub Pages

## [2.2.0] - 2026-07-19

### Added

- HTML reports (`report.html`) alongside Markdown and JSON
- Objective-first pipeline documentation and public GitHub project scaffolding
- Sample HTML report under `examples/`
- Makefile targets: `test`, `lint`, `benchmark`, `report`, `clean`
- Minimal GitHub Actions CI (unit tests, formatting, validator tests)

### Changed

- Artifact validators (`go` / `terraform` / `kubernetes` / `ansible`) never invoke the LLM judge
- Knowledge score is computed only over `validator: none` text tasks
- Validation is sourced exclusively from real tools (no judge bias in Validation)
- Reports include full prompt, response, extracted blocks, and complete validation logs

### Fixed

- Same-family judge blocked by default (override with `--allow-same-family-judge`)
- Incomplete `--no-judge` finals capped and marked non-comparable
- Empty answers score 0; forced verdict on judge parse failure

### Security

- Go validation runs with `CGO_ENABLED=0` and rejects `import "C"`
- Path traversal hardening for test / model names

## [2.1.0] - 2026-07-18

### Added

- Cross-family judge policy and `comparable` flag
- Adversarial unit coverage for scoring, judge parser, and validators
- Required sandbox toolchain: go, terraform, kubectl, kubeconform, ansible-playbook, ansible-lint

### Changed

- Kubernetes validation: local schema + `kubeconform -strict` (offline OpenAPI)
- Judge JSON parsing prefers last verdict-shaped object; strips `<think>` blocks
- Score scale hardened (empty → 0; hallucination cap; N/A cap)

## [2.0.0] - 2026-07

### Added

- Professional suite in `tests.json` (Go, Kubernetes, Terraform, Ansible, SRE, DevOps, Reasoning)
- Multi-backend support: Ollama, OpenAI-compatible, vLLM, LM Studio, OpenRouter
- Scoring model: Validation 40% + Knowledge 40% + Performance 20%
- `llm-bench test | judge | compare | smoke` CLI
