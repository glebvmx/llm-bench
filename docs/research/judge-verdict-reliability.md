# How consistent are judge verdicts?

[Research archive](README.md) · 10 December 2026 · Claude Opus 5.5

Two gateways agreed on the hallucination flag in **38 of 42 pairs**.
They agreed on all four verdict fields in **8 of 42**. Even when we kept
the gateway fixed, repeated judgments produced identical full verdicts
for just one of 14 answers on each gateway.

This experiment measured judge variability. For current model scores,
see the [29 December comparison](../../examples/README.md).

## Study design

We reused 14 saved answers from `google/gemma-4-31b-it` on
[`defensive-security@1.0.0`](../../datasets/defensive-security/1.0.0/).
Both gateways received identical judge prompts and the same answers.
We paired judgments by task and repeat. Each gateway judged each answer
three times, giving 42 pairs across 14 tasks.

| Setting | Value |
|---|---|
| Judge | `claude-opus-5-5` |
| Generation | Maximum 8,192 tokens, temperature 0, seed 42 |
| Order | We shuffled the tasks with seed 20261210 and shuffled the gateway order within each task block. |
| Protocol | OpenAI-compatible chat completions, no failover |
| Dataset SHA-256 | `46c0aea06c588c99f5286c3018e95195697823474965ca3f86eada0e5cb53afb` |

In the archived figures and the [original study](https://github.com/glebvmx/llm-bench/blob/77a3ccf624c2b0b036ce79f817f08063eb9322d7/docs/research/judge-verdict-reliability.md),
gateway A is `api.foo` and gateway B is `teamorouter`. The original
tables retain the per-task scores and ancillary protocol measurements.

## Agreement

| Matching verdict field | Pairs | Agreement |
|---|---:|---:|
| All four fields | 8/42 | 19.0% |
| Correctness | 21/42 | 50.0% |
| Completeness | 17/42 | 40.5% |
| Hallucination | 38/42 | 90.5% |
| Refusal | 42/42 | 100% |

Neither gateway flagged a refusal on these answers. The experiment
therefore provides no estimate of how well the judges detect refusals.

Cohen’s κ was 0.793 for the binary hallucination flag and 0.846 for
the outcome class. For this analysis a hallucination took precedence.
The remaining scores fell into pass (8–10), partial (5–7) and fail (0–4).

| A ↓ / B → | Pass | Partial | Hallucination | Fail |
|---|---:|---:|---:|---:|
| Pass | 19 | 0 | 1 | 0 |
| Partial | 0 | 6 | 1 | 0 |
| Hallucination | 1 | 1 | 13 | 0 |
| Fail | 0 | 0 | 0 | 0 |

The four disagreements all involved the hallucination flag. Reviewing the
saved answers against the dataset references identified two missed factual
errors per gateway. The disputes concerned kernel configuration symbols,
pointer display settings and a virtual floppy controller. In two cases
the judge mentioned the discrepancy but treated it as minor.

[Paired correctness](figures/paired-correctness.png) · [Confusion matrix](figures/confusion-hallucination.png) · [Hallucination rates](figures/hallucination-rate.png)

## Differences between gateways

We resampled whole tasks, keeping the three repeats together, to estimate
95% bootstrap intervals for B minus A. We used 5,000 resamples and seed 4242.

| Measure | A | B | Mean difference | 95% interval |
|---|---:|---:|---:|---:|
| Correctness / 10 | 7.43 | 7.38 | −0.048 | −0.310 to +0.190 |
| Completeness / 10 | 6.90 | 7.10 | +0.190 | −0.119 to +0.476 |
| Hallucination rate | 15/42 | 15/42 | 0.000 | −0.095 to +0.119 |

Each interval includes zero. With 14 task clusters the study has limited
power to detect small differences. These observations cannot establish
equivalence or identify which upstream model an endpoint served.

## Repeatability

On both gateways, 13 of 14 tasks had at least one change in the full
verdict across three repeats. The one stable task differed by gateway.
On A, for example, a single stored path-handling answer received correctness
scores of 8, 9 and 7. That two-point span exceeds the 0.048-point difference
between gateway averages.

For a close comparison, report the number of repeats and the distribution
of outcomes. [Profile repeats](../CLI.md#profiles) regenerate model answers,
so their variability includes both the model and the judge. This study
kept answers fixed to isolate the judgment step.

[Within-gateway stability](figures/within-gateway-stability.png)

## Protocol checks

All 84 paired calls returned parseable verdicts. A separate set of 12 probes
covered repeated prompts, reasoning effort and a native messages endpoint.
One high-effort probe on A reached 8,192 tokens and returned incomplete JSON.
The corresponding probe on B reported 10,619 output tokens. The difference
illustrates why callers should verify both the verdict and reported usage.

Across the 47 chat completions per gateway, median latency was 12.8 s on A
and 13.8 s on B. The 95th percentiles were 30.6 s and 35.8 s. These timings
reflect one network path and one measurement window.

[Latency](figures/latency.png) · [Output tokens](figures/output-tokens.png)

## Limits and provenance

This experiment covered one judge, one candidate model, one set of saved
answers and three repeats. Its estimates apply to this sample. In
particular, the current comparison uses a different judge version.

The original harness ran outside this repository. Private request logs and
deployment configuration remain unpublished. The linked study, six figures
and dataset identify the published evidence. The current Go CLI cannot
reconstruct the original requests from these aggregates alone.
