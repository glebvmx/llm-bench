# Contributing to LLM Bench

Please read the [code of conduct](CODE_OF_CONDUCT.md) before participating.
Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## Development setup

Use Go 1.26.12, Make and `sha256sum`. The race detector needs a C compiler.
Unit tests use fixed responses and run without provider credentials.

```bash
git clone https://github.com/glebvmx/llm-bench.git
cd llm-bench
make test
make lint
make build
./llm-bench --help
```

`make integration` prepares the Docker sandbox on a dedicated Linux/amd64
host, then exercises real validators with fixture responses. Read the
[sandbox instructions](sandbox/README.md) first. Keep live model calls
out of tests and examples that run automatically.

## Adding a task

1. Edit the default [tests.json](tests.json) or prepare a new version of
   the [defensive-security dataset](datasets/defensive-security/1.0.0/).
   Preserve the inputs and manifest of every published profile version.
2. Give the task a unique `name` in snake_case, a `category`, a concise
   `prompt` and a `validator`. Choose `go`, `terraform`, `kubernetes` or
   `none`.
3. Request one fenced block in the expected language for an artifact task.
   A text task uses `none` and an independent judge.
4. Add fixtures for expected outcomes. Update counts, hashes, embedded
   dataset metadata and the affected [tests](internal/bench/data_test.go).
5. Run the checks above and review the generated reports. A source build
   embeds updated datasets. Use `--tests PATH` to try a custom suite.

## Adding a validator

Keep validation in [internal/bench](internal/bench). Update the dataset
checks, extraction language aliases, validator dispatch, scoring and
reporting. Extend the [sandbox preparation](sandbox/prepare.sh) and
preflight checks for new dependencies. Pin and verify each tool before
processing model output. Use a fixed command and pass generated code as
data. Preserve the offline execution boundary.

Cover successful validation, malformed content, multiple code blocks,
missing tools and resource limits. A tool failure must remain distinct
from an answer that fails validation. The judge evaluates text tasks only.

## Adding a backend

Try an OpenAI-compatible endpoint before introducing a new adapter.
For a local server, choose the installed model ID and run the following
without hosted credentials.

```bash
./llm-bench test "$MODEL" --backend openai \
  --base-url http://127.0.0.1:8000/v1 --no-judge
```

Cover request encoding, authentication scope, limits, invalid responses,
usage metadata and timeouts with a local HTTP fixture. Update the
[CLI guide](docs/CLI.md) for changes to flags or environment settings.

## Pull requests

- Use a focused branch, format with `gofmt` and add Go tests alongside the
  affected package. Keep reproducibility fixtures and historical measurements
  intact.
- Explain changes in scoring or validation semantics and demonstrate their
  effect on fixed inputs. Include compatibility checks for old JSON reports.
- Update user-facing documentation and [CHANGELOG.md](CHANGELOG.md).
- Fill out the pull request template and check CI on the submitted commit.
  Keep keys, private logs and live run directories out of Git.

For publication steps, see [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md).
