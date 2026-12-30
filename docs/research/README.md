# Research and archives

[Documentation](../README.md) · [Current comparison](https://glebvmx.github.io/llm-bench/)

## 30 December 2026 · Eight models

All eight models in the [OpenRouter batch](../models.md#batch-selection)
completed both suites with Claude Opus 5.6 as judge. The [measurement notes](../../examples/README.md#30-december-2026)
describe retries and output limits. The [aggregate data](../../examples/measurements/2026-12-30.json)
includes pass counts, score components and API timings.

## 29 December 2026 · Four models

The [measurement notes](../../examples/README.md#29-december-2026) cover GLM 5.2, Gemma 4 31B IT,
DeepSeek V4 Flash 0731 and Qwen3.6 35B A3B. The judge was Claude Opus 5.6.
Each model completed the main suite and a single security run. The
[aggregate data](../../examples/measurements/2026-12-29.json) flags series with mixed token limits.

## 10 December 2026 · Judge reliability

[How consistent are judge verdicts?](judge-verdict-reliability.md) examines
42 paired judgments of the same saved answers across two API gateways.
It measures how often a verdict changes when the answer stays fixed.

## Earlier results · Claude Opus 5.5

- [Original main and security tables](https://github.com/glebvmx/llm-bench/blob/9343cf346e210fbf5cca237e531489b51aa0a166/README.md#example-results)
- [Five models, three repeats each](../../examples/profile-results.json)
- [Archived HTML reports](../../examples/README.md#archive)

The older security measurements summarize three repeats. The current
comparison uses one run and a different judge. Keep these series separate
when interpreting changes in model quality.
