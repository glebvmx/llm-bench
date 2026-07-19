# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
