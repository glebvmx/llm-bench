# Contributing to LLM Bench

Start with the [documentation](docs/README.md) and the
[code of conduct](CODE_OF_CONDUCT.md). Report vulnerabilities through
the [private reporting process](SECURITY.md#reporting-a-vulnerability).

## Development setup

Use Go 1.26.12 to match CI, Make, Bash, Git and GNU coreutils. Install a C
compiler for the Go race detector. Run these checks from a source checkout
without model or judge credentials.

```bash
make lint
make test
```

`make lint` checks formatting and runs `go vet`. Format changed Go files with
`gofmt`. The test suite checks batch commands and runs Go tests with race
detection using fixed responses.
The Pages test uses Google Chrome when installed. It checks phone and
desktop layouts, sorting and filtering on the GitHub runner.

On a dedicated Linux/amd64 host with [Docker](sandbox/README.md), run
`make integration` to exercise the full workflow and real validators with
fixtures. Preparation downloads pinned tools. The validators run offline.
You can also link the sandbox job from [CI](.github/workflows/ci.yml).

## Adding a task

1. Try a custom JSON array with `--tests PATH` before changing the
   [default suite](tests.json). For a profile, create a new version directory
   with its own manifest. Keep published versions intact.
2. Supply a unique `name` in snake_case, a `category`, a precise `prompt` and
   a `validator`. Request one fenced block for `go`, `terraform` or `kubernetes`.
   Use `none` for a written answer evaluated by the judge.
3. Add fixtures for a passing answer and a plausible failure. Check the
   [dataset tests](internal/bench/data_test.go), counts and hashes.
   Explain any effect on comparisons with earlier results.
4. Update the [benchmark guide](docs/benchmark.md). For a profile, document
   its reference evidence and rubric in the new dataset directory.

## Changing a validator or backend

**Validators.** Update dataset checks, code extraction, dispatch, scoring
and reports in [the Go package](internal/bench/). Pin tools in
[sandbox preparation](sandbox/prepare.sh) and probe them before generation.
Pass model output as data to a fixed command. Cover malformed or multiple
blocks, missing tools and resource limits. Keep infrastructure errors
distinct from failing answers.

**Backends.** Check the [supported endpoints](docs/models.md) first. For
new behavior, use a local HTTP fixture to test request encoding, credential
scope, limits, invalid responses, timeouts and usage. Keep paid calls out of
automated checks. Document new flags and environment variables in the
[CLI reference](docs/CLI.md).

## Pull requests

- Keep each branch focused. Add tests beside the affected package. For
  scoring changes, show the before and after values on fixed inputs and
  check that old JSON reports remain readable. Preserve the
  [migration reference](internal/bench/testdata/README.md).
- Update the affected guides and [changelog](CHANGELOG.md). When publishing
  reviewed aggregates, identify the dataset, judge, run count and any
  limits on comparability. Keep historical measurements intact.
- Complete the [PR checklist](.github/PULL_REQUEST_TEMPLATE.md) and check CI
  on the submitted commit. Keep secrets, private logs and raw runs out of Git.

Maintainers follow the [release checklist](RELEASE_CHECKLIST.md) for publication.
