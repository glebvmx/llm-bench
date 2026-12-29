# Release checklist

The release process publishes a single tested Linux/amd64 binary. PR and
main CI run tests. Pushing a tag does not build or publish anything.
A maintainer runs [Release](.github/workflows/release.yml) manually for
the approved tag.

## 1. Prepare the source

- [ ] Check existing releases, drafts, tags, packages and pending build jobs.
      Reserve the next available version for changed build inputs. If an
      artifact already exists for the version, recover its original bytes,
      trusted SHA-256 and source commit.
- [ ] Set `Version` in [internal/bench/data.go](internal/bench/data.go).
      Add a dated `## [X.Y.Z]` section in [CHANGELOG.md](CHANGELOG.md).
- [ ] Update the supported line in [SECURITY.md](SECURITY.md) and review
      user-facing docs. Preserve the versions and judge names on historical
      measurements.
- [ ] Record the tested source commit. Confirm successful [CI](.github/workflows/ci.yml)
      for that commit and the resulting merge on `main` before publication.
- [ ] Check that the tree and publication files contain no credentials,
      private logs or live results.

## 2. Verify and retain the artifact

- [ ] Verify `make lint`, `make test`, workflow lint and `make integration`
      for the approved source. The integration suite uses Docker and fixture
      responses. See [sandbox setup](sandbox/README.md).
- [ ] For a new build only, use a clean Linux/amd64 checkout of that commit
      with Go 1.26.12. Run `make build` once. It writes `build/llm-bench`
      and `build/SHA256SUMS`. Record the version, source SHA, build inputs,
      durable artifact location and SHA-256 in the trusted build record.
- [ ] Compare the executable's checksum with the trusted record before use.
      Run `(cd build && sha256sum -c SHA256SUMS)`, `./llm-bench --version`
      and `./llm-bench --help`. Keep both files for publication and recovery.
- [ ] Resolve missing files or mismatched digests by retrieving the original
      pinned artifact. Keep the source version and trusted checksum intact.

## 3. Publish an approved release

- [ ] Confirm publication approval. Create the annotated `vX.Y.Z` tag on
      the recorded commit and push that exact tag.
- [ ] Create a draft release for the existing tag. Attach only `llm-bench`
      and `SHA256SUMS` from the verified build directory.
- [ ] Run **Release** with the tag selected as the workflow ref. Supply
      the full source commit as `source_sha` and the trusted binary digest
      as `binary_sha256`.
- [ ] The read-only workflow checks the tag, commit, version, changelog
      section and CI result. Download the draft assets and verify the binary
      against both the trusted digest and the checksum file. Publish the
      verified draft from the maintainer account with notes from the changelog.

## 4. Confirm publication

- [ ] Verify the release workflow conclusion, published tag, notes and both
      downloadable files. Compare the published binary with the recorded
      SHA-256. Check Pages if `examples/` changed.
- [ ] If publication was interrupted, inspect the tag, draft, public release
      and workflow logs before retrying. Retain the tested artifact and its
      digest for any retry.
