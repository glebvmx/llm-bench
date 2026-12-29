## Summary

Describe the problem and how the change addresses it.

## Benchmark impact

Describe any changes to tasks, scoring, validator behavior, cached answers,
report compatibility or provider usage. Include a fixture example for changed
outcomes.

## Verification

- [ ] `make lint`
- [ ] `make test` including the race detector
- [ ] `make integration` on Linux/amd64 with Docker, or link to the CI fixture run
- [ ] Documentation and changelog reflect user-visible changes
- [ ] The diff contains no credentials, private logs or live benchmark results

Link the checks for this commit and explain any skipped verification.
