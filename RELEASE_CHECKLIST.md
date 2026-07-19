# Release Checklist

Use this list before tagging a public release (e.g. `v2.2.0`).

## Quality

- [ ] `make test` passes
- [ ] `make lint` passes (formatting + ruff when available)
- [ ] Validator unit / integration tests green (`tests/`)
- [ ] Offline smoke green: `./llm-bench smoke` or `./scripts/smoke_test.sh`
- [ ] Full benchmark is reproducible on a clean machine with `./install_deps.sh`

## Docs & samples

- [ ] README updated (Quick Start, Requirements, sample results)
- [ ] `docs/architecture.md` and `docs/CLI.md` match current CLI / scoring
- [ ] `CHANGELOG.md` has a complete entry for this version
- [ ] `examples/sample-report.html` refreshed from a recent comparable run
- [ ] GitHub Pages workflow green; sample link renders at
      `https://glebvmx.github.io/llm-bench/sample-report.html`
- [ ] Version in `pyproject.toml` matches the release tag

## Safety

- [ ] No plaintext secrets in the tree (`git grep` for API keys / tokens)
- [ ] `secrets/*.env`, `.sops.yaml`, `.env*`, `age.key` ignored / untracked
- [ ] Only `secrets/*.env.example` and `.sops.yaml.example` are committed for secrets setup
- [ ] `results/` not committed (sample report lives under `examples/` only)
- [ ] SECURITY.md contact / process still accurate
- [ ] If this history ever contained real secrets (even encrypted), rotate keys before the first public push

## GitHub

- [ ] CI workflow green on the release commit
- [ ] Issue / PR templates present under `.github/`
- [ ] LICENSE, CODE_OF_CONDUCT.md, CONTRIBUTING.md present
- [ ] Tag annotated: `git tag -a vX.Y.Z -m "vX.Y.Z"`
- [ ] Release notes pasted from CHANGELOG

## Optional publish notes

- [ ] Compare board uses only `comparable: true` runs
- [ ] Published scores document the judge model **and** backend (prefer OpenRouter / frontier; note if a local judge was used and why it was trusted)
- [ ] Perf reference (`LLM_BENCH_PERF_REF`) documented if non-default
- [ ] README Quick Start still shows OpenRouter judge as the recommended path
