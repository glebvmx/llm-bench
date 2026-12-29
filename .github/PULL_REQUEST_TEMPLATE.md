## Summary

What changes for a user or maintainer? Link the issue or documentation
that explains the need.

## Benchmark impact

Describe any effects on datasets, scoring, validators, retries, stored
reports or provider usage. For changed outcomes, give a fixed input and
the expected result before and after.

## Verification

Link the checks for this commit. Explain any skipped checks.

- [ ] Formatting and vet pass with `make lint`.
- [ ] Batch fixtures and race tests pass with `make test`.
- [ ] Sandbox integration passes on Linux/amd64 with Docker or in CI.
- [ ] Updated docs, links and changelog match the change.
- [ ] The diff excludes credentials, private logs and raw benchmark runs.
- [ ] Any published aggregates have been reviewed for provenance, completeness and ranking eligibility.
