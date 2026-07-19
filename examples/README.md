# Examples

Sample artifacts you can open without running a full benchmark.

## `sample-report.html`

HTML report produced by LLM Bench for a local model run
(`gpt-oss:20b`) with an OpenRouter judge
(`anthropic/claude-sonnet-4.6` via `--judge-backend openrouter`).

Open it in a browser:

```bash
xdg-open examples/sample-report.html
# or
python3 -m http.server -d examples 8000
```

Scores and per-test detail match a real `results/<model>/report.html` layout:

- Validation / Knowledge / Performance / Final cards
- Per-test PASS/FAIL table
- Full prompts, responses, extracted blocks, validator logs

Fresh runs write reports under `results/` (gitignored). Refresh this sample
before a public release — see [RELEASE_CHECKLIST.md](../RELEASE_CHECKLIST.md).
