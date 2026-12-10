# Release Checklist

The version line is **0.x**. The version lives in `benchmark/__init__.py` and is the single
source of truth — `pyproject.toml` reads it through `[tool.setuptools.dynamic]`. Do not
edit a version number anywhere else.

## 1. Prepare

- [ ] `__version__` in `benchmark/__init__.py` bumped to the new version
- [ ] `CHANGELOG.md` has a section for that version, with the date
- [ ] `SECURITY.md` lists the new line as supported
- [ ] `examples/` refreshed from a recent comparable run — the version inside the HTML
      report is the version of the run that produced it
- [ ] README / `docs/` updated for every user-visible change

## 2. Quality gates

- [ ] `make test` passes
- [ ] `make lint` passes (black + ruff)
- [ ] `actionlint .github/workflows/*.yml` passes
- [ ] A full benchmark run is reproducible on a clean machine (`./install_deps.sh`)
- [ ] The wheel installs and the CLI starts (`llm-bench --help`). The wheel ships the library
      and the CLI; the 70-test suite (`tests.json`) and the profile datasets live in the
      checkout, so the benchmark runs from a clone

## 3. Publish

- [ ] Merged through a PR; CI green on `main`
- [ ] No plaintext secrets in the tree (`git grep` for API keys / tokens)
- [ ] `results/` not committed — samples live under `examples/` only
- [ ] Annotated tag: `git tag -a vX.Y.Z -m "vX.Y.Z"`
- [ ] `git push origin vX.Y.Z`

Pushing the tag starts `.github/workflows/release.yml`, which re-checks out the published
tag, verifies that the tag matches the package version, builds and installs the wheel, runs
black / ruff / pytest, extracts the `CHANGELOG` section for that version, and publishes
the GitHub release with it.

## 4. After the release

- [ ] The GitHub release exists and its notes match the `CHANGELOG` section
- [ ] The release workflow run is green
- [ ] Pages redeployed if `examples/` changed
