# Examples

Sample artifacts you can open without running a full benchmark.

## `sample-report.html`

HTML report for `google/gemma-4-26b-a4b-it`, rendered with LLM Bench 2.3.0 from a stored
70-test run; the judge was `claude-opus-5-5` on teamorouter
(`--judge-backend teamorouter`).

Open it in a browser:

```bash
xdg-open examples/sample-report.html
# or
python3 -m http.server -d examples 8000
```

Scores and per-test detail match a real `results/<model>/report.html` layout:

- Validation / Knowledge / Performance / Final cards
- Per-test PASS/FAIL table
- Full prompts, responses, extracted blocks, validator logs, judge verdicts

Fresh runs write reports under `results/` (gitignored). Refresh this sample
before a public release — see [RELEASE_CHECKLIST.md](../RELEASE_CHECKLIST.md).

## `profile-sample-report.html`

HTML report for the `defensive-security` profile, rendered from a real 14-task run of
`google/gemma-4-31b-it` with `claude-opus-5-5` on teamorouter as judge. It shows the
profile sections: outcomes, coverage, refusal metrics, quality, judge audit, efficiency.

## `profile-results.json`

Compact metrics of every measured profile run: outcomes, coverage, refusal, quality,
judge audit and efficiency blocks, plus the dataset hash and the pinned inference
parameters recorded in `run_config`.
