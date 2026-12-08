# Examples

Sample artifacts you can open without running a full benchmark.

## `sample-report.html`

HTML report for `google/gemma-4-26b-a4b-it`, rendered by LLM Bench 1.0.0 from a stored
70-test run: model served by OpenRouter, judge `claude-opus-5-5` on teamorouter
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
