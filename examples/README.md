# Examples

Sample artifacts you can open without running a full benchmark.

## `sample-report.html`

HTML report for `google/gemma-4-26b-a4b-it`, rendered from a stored 70-test run; the model
under test was served locally, the judge was `claude-opus-5-5` on teamorouter
(`--judge-backend teamorouter`).

The version in the header (`v2.2.0`) is the version of the **run** that produced the numbers, not
the version of the current build: the sample is re-rendered from the stored result, so it stays
identical to what `render_report_html` produces.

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

HTML report for the `defensive-security` profile, rendered from a real three-run
(`--runs 3`) measurement of `google/gemma-4-31b-it` with `claude-opus-5-5` as judge. It shows
the profile sections: outcomes, coverage, refusal metrics, quality, judge audit, efficiency and
the stability block with the unstable tests. The version in its header (`v2.3.0`) is the
version of that run.

## `profile-results.json`

The file contains five series of three runs each. Outcomes, coverage, refusal, quality,
judge audit and efficiency describe the first run. The `evaluation`, `comparable` and
`stability` fields describe the full series. The `run_config` records the dataset hash
and inference parameters.

The Qwen3-Coder entry uses the December 10 rerun, with 42 of 42 evaluations.
Its `source` links to the GitHub Actions run. The published JSON includes aggregate
metrics and per-task outcomes.
