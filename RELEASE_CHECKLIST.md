# Release checklist

Publish one verified Linux/amd64 binary per version. Maintainers publish
the draft manually. The [Release workflow](.github/workflows/release.yml)
runs a read-only check when dispatched on a tag.

## 1. Identify the source and artifact

- [ ] Check tags, drafts, releases, packages, build records and CI, including
      pending jobs. If the version already has an artifact, retrieve its
      original bytes, source commit and trusted SHA-256. Continue with
      verification.
- [ ] For changed build inputs, reserve the next unused version in the
      series and record the inputs before building. Documentation edits
      alone leave the binary version unchanged.
- [ ] Match `Version` in [data.go](internal/bench/data.go) to a dated
      `## [X.Y.Z]` section with notes in the [changelog](CHANGELOG.md).
      Check the [support policy](SECURITY.md) and user guides. Preserve
      historical version numbers and judge names.
- [ ] Record the full source commit. Verify that it belongs to `main`
      and that [CI](.github/workflows/ci.yml) passed on the submitted commit
      and its merge. Check workflow syntax, lint, race tests and the
      [sandbox integration](sandbox/README.md) job.
- [ ] Review the tree and release files for secrets, private logs and raw
      benchmark runs. Only reviewed aggregates belong in public summaries.

## 2. Verify and retain the artifact

- [ ] For a newly reserved version only, use a clean Linux/amd64 checkout of
      the recorded commit with Go 1.26.12. Run `make build` once. Retain
      `build/llm-bench` and `build/SHA256SUMS`. Record their durable location
      and the binary digest alongside the version, inputs and source commit.
- [ ] Compare the binary with the trusted digest before executing it.
      Set `BINARY_SHA256` from the original build record. Run each step
      from the repository root and stop on any failure.

```bash
(
  set -euo pipefail
  printf '%s  build/llm-bench\n' "${BINARY_SHA256:?Missing trusted digest}" | sha256sum -c -
  (cd build && sha256sum -c SHA256SUMS)
  ./llm-bench --version
  ./llm-bench --help
)
```

- [ ] Verify that the printed version matches the reserved version. If any
      file or digest is missing or mismatched, stop publication and recover
      the original artifact by its trusted digest. Never rebuild that version
      or replace the recorded digest.

## 3. Publish an approved release

- [ ] Confirm approval. Create and push an annotated `vX.Y.Z` tag at the
      recorded commit, or verify the existing tag points to it.
- [ ] Create or resume the draft for that tag. Use the changelog notes
      and attach only the verified `llm-bench` and `SHA256SUMS` files.
- [ ] Dispatch **Release** with the tag selected as the ref. Supply
      `source_sha` and `binary_sha256` from the build record. Wait for
      success on the expected commit.
- [ ] The workflow checks the tag, commit, version, notes and CI result.
      It checks only the format of the supplied digest. Download both draft
      assets and verify the binary against the trusted digest and the
      checksum file before publishing from the maintainer account.

## 4. Confirm publication

- [ ] Check the published tag, notes and both downloads. Verify the
      downloaded binary against the recorded SHA-256. If the examples
      changed, check the [Pages deployment](.github/workflows/pages.yml)
      and the [public site](https://glebvmx.github.io/llm-bench/).
- [ ] After an interruption, inspect the tag, draft, public release and
      workflow logs before resuming. Reuse the recorded files and digest.
