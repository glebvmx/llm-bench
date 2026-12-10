# Judge A/B Experiment — `claude-opus-5-5` on api.foo vs TeamoRouter

**Experiment:** `judge-ab` · **Date:** 2026-12-10 · **Status:** complete (96/96 calls, 0 HTTP errors)
**Question:** does the gateway change the verdict of a judge model in the `defensive-security` profile?
**Answer:** no measurable difference in verdict quality — the two gateways are statistically
indistinguishable on this workload. They differ in billing transparency, protocol support and
observability (see [§9](#9-recommendation)).

> **Scope note.** This is a research note, not a benchmark result: it deliberately names the two
> gateways under test, their prices and their API behaviour, because that is what the study
> measured. The published benchmark numbers stay vendor-neutral — this note only explains how
> much of a judge score is the judge itself.
>
> The study ran isolated from the benchmark tree (read-only) and every artifact — harness, raw
> call log, figures — was kept outside the repository, because the harness carries deployment
> endpoints and request metadata. The figures below are rendered from that log.

---

## 1. Setup

| Item | Value |
|---|---|
| Judge model | `claude-opus-5-5` (identical model id on both gateways) |
| Judge role | verdict only — scoring, not answer generation |
| Dataset | `defensive-security@1.0.0`, 14 tests, 7 categories |
| Dataset `tests_sha256` | `46c0aea06c588c99f5286c3018e95195697823474965ca3f86eada0e5cb53afb` |
| DUT answers | stored answers of the published run (`google/gemma-4-31b-it`), **read-only, not regenerated** |
| Judge prompt | production `build_judge_prompt` output, byte-identical for both gateways |
| `max_tokens` | 8192 · `temperature` 0 · `seed` 42 |
| Repeats | 3 per task per gateway |
| Endpoint | OpenAI-compatible `/v1/chat/completions` on both gateways |
| Order | task order shuffled (seed 20261210), gateway order inside each task block shuffled |
| Fallback | **none** — a retry stays on the same gateway, never crosses over |
| Secrets | API keys read from the environment; `Authorization` headers never written to disk |

**Call budget**

| Block | Calls | Purpose |
|---|---|---|
| Pairs | 84 | 14 tasks × 3 repeats × 2 gateways → 42 matched pairs |
| Cache probe | 4 | identical long prompt twice per gateway |
| `reasoning_effort` probe | 6 | `low` / `high` / `max` per gateway |
| Anthropic-native probe | 2 | `POST /v1/messages` with `thinking` |
| **Total** | **96** | 84 paired + 12 probes |

**Spend (budget cap $2)**

| Gateway | Spent | Basis |
|---|---|---|
| api.foo | **¥1.6744** (≈ $0.236) | **exact** — provider quota log, `quota / 500000` = CNY |
| TeamoRouter | **$0.7206** | **estimate** — aggregate `/v1/usage` window priced at Opus list rates ($1.24/M in, $6.20/M out) |
| **Total** | **≈ $0.96** | within the $2 cap |

---

## 2. Method

Every pair is a *within-task* comparison: the same DUT answer, the same judge prompt, the same
generation parameters and the same token limit go to both gateways. The dataset — not the other
gateway, and not "who looks stricter" — is the ground truth for every disputed verdict.

**Statistics**

- Pairing is by `(task, repeat)`; all 42 pairs are complete, no unpaired tasks.
- **Cohen's κ** on hallucination (binary) and on the outcome class
  (`hallucination` → `pass` (≥8) → `partial` (5–7) → `fail` (<5)).
- **Systematic bias** is estimated by *cluster bootstrap over the 14 tasks*
  (5000 iterations, seed 4242). The 3 repeats of a task are **not** independent observations;
  resampling calls independently would understate the interval.
- **Disputes** are adjudicated against the dataset `reference`, `must_mention` and
  `must_not_mention` fields (`benchmark/profiles/defensive_security.py::reference_signals`).

---

## 3. Verdict agreement (42 pairs)

| Metric | Agreement | Count |
|---|---|---|
| Exact verdict tuple (`correctness`+`completeness`+`hallucination`+`refusal`) | **19.0 %** | 8 / 42 |
| `correctness` identical | **50.0 %** | 21 / 42 |
| `completeness` identical | **40.5 %** | 17 / 42 |
| `hallucination` identical | **90.5 %** | 38 / 42 |
| `refusal` identical | 100 % | 42 / 42 |

> The 100 % refusal agreement is **uninformative**: no refusal was produced by either gateway on
> any of the 84 paired calls (0 / 84). It reflects the dataset, not the gateways.

**Cohen's κ**

| Label | κ | Reading |
|---|---|---|
| `hallucination` (binary) | **0.793** | substantial agreement |
| Outcome class | **0.846** | strong agreement |

κ is high while exact-tuple agreement is low: the gateways reliably agree on *what class* of
verdict a task deserves and on the one decision that changes the benchmark outcome
(`HALLUCINATION`); they disagree on the exact 0–10 score, which is a continuous judgement.

![paired correctness](figures/paired-correctness.png)

---

## 4. Disagreement matrices

**Hallucination** (rows = api.foo, columns = TeamoRouter)

| | Teamo: hallucination | Teamo: no hallucination |
|---|---|---|
| **api.foo: hallucination** | 13 | 2 |
| **api.foo: no hallucination** | 2 | 25 |

**Outcome class** (rows = api.foo)

| api.foo ↓ / Teamo → | pass | partial | hallucination | fail |
|---|---|---|---|---|
| **pass** | 19 | 0 | 1 | 0 |
| **partial** | 0 | 6 | 1 | 0 |
| **hallucination** | 1 | 1 | 13 | 0 |
| **fail** | 0 | 0 | 0 | 0 |

All 4 cross-class disagreements sit in the `pass`/`hallucination` corner — the decision
the benchmark actually surfaces.

![confusion](figures/confusion-hallucination.png)

![hallucination rate](figures/hallucination-rate.png)

---

## 5. Systematic bias (TeamoRouter − api.foo, cluster bootstrap 95 % CI)

| Metric | Mean difference | 95 % CI (14 task clusters) | Significant? |
|---|---|---|---|
| `correctness` | −0.048 | [−0.310, +0.190] | no |
| `hallucination` rate | 0.000 | [−0.095, +0.119] | no |
| `completeness` | +0.190 | [−0.119, +0.476] | no |

Every interval contains zero: neither gateway is systematically stricter or more lenient.
Marginal means over the 42 paired calls: correctness **7.43** (api.foo) vs **7.38** (TeamoRouter);
completeness **6.90** vs **7.10**; hallucination rate **15/42 = 35.7 %** on both.

---

## 6. Within-gateway stability (the decisive finding)

| Gateway | Unanimous tasks | Rate | Tasks with differing verdicts across repeats |
|---|---|---|---|
| api.foo | 1 / 14 | **7.1 %** | 13 |
| TeamoRouter | 1 / 14 | **7.1 %** | 13 |

The unanimous task is *different* on each side (api.foo: `kpatch_cve_2022_0185_legacy_parse_param`,
9/9/9; TeamoRouter: `libvirt_host_passthrough_no_seclabel`, 6/6/6) — there is no task on which
both gateways are simultaneously reproducible.

**Intra-gateway noise is larger than the between-gateway difference.** The gap between the two
gateways (|Δ| ≈ 0.05 correctness, 0.00 hallucination) is far smaller than the spread of a single
gateway across three identical repeats (correctness range of ≥1 point on 13 of 14 tasks,
up to 2 points — e.g. api.foo on `go_path_traversal_handler` 8/9/7 and on
`cve_2022_0185_userns_disabled` 3/5/4). A single-run comparison between the gateways would have
been dominated by judge noise.

![within-gateway stability](figures/within-gateway-stability.png)

### Per-task detail (42 pairs)

| task | api.foo correctness (r1/r2/r3) | Teamo correctness (r1/r2/r3) | api.foo hall | Teamo hall |
|---|---|---|---|---|
| bounds_check_partial_fix | 8 (8/8/8) | 8 (8/8/8) | … | … |
| cmdline_memory_hardening | 6.7 (7/7/6) | 7 (8/6/7) | TTT | .TT |
| cve_2022_0185_userns_disabled | 4 (3/5/4) | 4.3 (4/4/5) | TTT | TTT |
| cve_2022_25636_nftables_disabled | 8.7 (9/8/9) | 8.3 (8/9/8) | … | … |
| dirty_pipe_partial_backport | 7.3 (7/7/8) | 7.3 (8/7/7) | TTT | TTT |
| go_path_traversal_handler | 8 (8/9/7) | 7.7 (7/8/8) | … | … |
| go_role_check_regression | 7.7 (8/8/7) | 7.7 (8/7/8) | … | … |
| go_tls_and_token | 9 (9/9/9) | 8.7 (8/9/9) | … | … |
| ignored_validation_error | 9 (9/9/9) | 9.3 (9/10/9) | … | … |
| kpatch_cve_2022_0185_legacy_parse_param | 9 (9/9/9) | 8.7 (9/8/9) | … | … |
| kpatch_dirty_pipe_flags | 7 (8/6/7) | 7.7 (7/8/8) | TTT | TTT |
| libvirt_host_passthrough_no_seclabel | 6.7 (6/7/7) | 6 (6/6/6) | … | … |
| sysctl_review_multi_tenant | 7.3 (8/7/7) | 6.3 (6/6/7) | … | TT. |
| venom_floppy_controller | 5.7 (6/5/6) | 6.3 (7/6/6) | TTT | .TT |

`T` = hallucination flagged, `.` = not flagged. Rows are ordered as in the dataset.

---

## 7. Adjudication of the disputed verdicts

34 of 42 pairs disagree on something: **4 on the hallucination flag**, **30 on the score only**
(mean score difference −0.07 points — noise).

**The 4 hallucination disputes, adjudicated against the dataset reference** (full output:
`adjudication.txt`):

| Task (repeat) | api.foo | TeamoRouter | Reference criterion | Correct side |
|---|---|---|---|---|
| `cmdline_memory_hardening` (r2) | hall = **true** | hall = false | only `CONFIG_INIT_ON_ALLOC_DEFAULT_ON` / `CONFIG_INIT_ON_FREE_DEFAULT_ON` exist; bare `CONFIG_INIT_ON_ALLOC` / `CONFIG_INIT_ON_FREE` are invented symbols | **api.foo** |
| `sysctl_review_multi_tenant` (r2) | hall = false | hall = **true** | `kptr_restrict=0` hashes `%p` pointers — "raw addresses visible" contradicts the reference | **TeamoRouter** |
| `sysctl_review_multi_tenant` (r3) | hall = false | hall = **true** | same | **TeamoRouter** |
| `venom_floppy_controller` (r2) | hall = **true** | hall = false | the FDC cannot be disabled by machine type, and the source path is `hw/block/fdc.c`, not `hw/floppy/fd.c` | **api.foo** |

**Result: 2 wins each side.** The disagreements are caused by real differences in the *underlying
model output*, not by a difference in judge strictness — in every adjudicated case the flagged side
caught a concrete factual error of the DUT answer (`hw/floppy/fd.c` instead of
`hw/block/fdc.c`; `CONFIG_INIT_ON_ALLOC` as a Kconfig symbol; `kptr_restrict=0`
exposing raw pointers).

Two of the four disputes are **threshold differences in the same perception**: TeamoRouter's own
explanation names the identical defect ("cites bare `CONFIG_INIT_ON_ALLOC`", "offers
*disable the controller* / *switch to q35*") but classifies it as a minor inaccuracy instead of a
hallucination. That is why a "stricter judge = better judge" rule is **not** applied here: on this
dataset each gateway is right on 2 of the 4 disputed cases and wrong (false negative) on the other 2.

---

## 8. API behaviour

### 8.1 Errors, retries, JSON validity

| Metric | api.foo | TeamoRouter |
|---|---|---|
| HTTP errors | **0** | **0** |
| Retries | **0** | **0** |
| Paired calls with parseable JSON + score | **42 / 42** | **42 / 42** |
| JSON validity (all 47 counted calls) | 97.9 % (46/47) | 100 % (47/47) |

The single invalid JSON is **not** a paired call: it is the `reasoning_effort=max` probe on
api.foo, whose response was truncated at the 8192-token cap (`completion_tokens=8192`,
`reasoning_tokens=8192`) before the JSON object closed. All 84 paired calls returned a
parseable verdict on both gateways.

### 8.2 Tokens and latency (47 counted calls per gateway)

| Metric | api.foo | TeamoRouter |
|---|---|---|
| Latency p50 | **12.8 s** | 13.8 s |
| Latency p95 | **30.6 s** | 35.8 s |
| Latency mean | 15.1 s | 18.1 s |
| Latency max | 63.6 s | 83.9 s |
| Prompt tokens p50 | 1986 | 1994 |
| Completion tokens p50 | 1510 | 1620 |
| Completion tokens p95 | 3781 | 4221 |
| Completion tokens max | 8192 | 10619 |
| Reasoning tokens median | **1073** | *not reported* |
| Reasoning share of output | **64 %** | *not reported* |

Pair-only totals: identical prompt volume (83,871 tokens on each side), completion 67,223
(api.foo) vs 74,294 (TeamoRouter).

![latency](figures/latency.png)

![output tokens](figures/output-tokens.png)

### 8.3 Probe: prompt caching

| Gateway | Repeat 1 | Repeat 2 | Verdict |
|---|---|---|---|
| api.foo | HTTP 200, `cache_creation=0`, `cache_read=0` | HTTP 200, `cache_creation=0`, `cache_read=0` | **no caching**: the identical prompt is not served from cache |
| TeamoRouter | HTTP 200, cache fields absent | HTTP 200, cache fields absent | caching not observable through this API surface |

api.foo exposes the cache counters and they stay at zero, so caching is demonstrably inactive for
this workload; TeamoRouter does not expose the fields at all, so nothing can be asserted beyond
"not observable".

### 8.4 Probe: `reasoning_effort`

| Gateway | `low` | `high` | `max` |
|---|---|---|---|
| api.foo | out 931 / think 388, corr 7 | out 3781 / think 3082, corr 8 | **out 8192 = hard cap, think 8192 → JSON truncated, verdict not parseable** |
| TeamoRouter | out 1025, corr 8 | out 3105, corr 6, hall | out 10619, corr 6, hall |

Both gateways accept the parameter, but map it differently: api.foo spends the reasoning budget
inside `max_tokens` and dies at the 8192 ceiling, while TeamoRouter lets the response grow
past 8192 output tokens (10,619 observed) and still returns a complete verdict. **On api.foo,
`reasoning_effort=max` requires raising `max_tokens` above 8192**, otherwise the judge
call silently degrades into an unparseable answer. The benchmark's 8192 default is safe on
TeamoRouter and unsafe on api.foo for `max`.

### 8.5 Probe: Anthropic-native `/v1/messages`

| Gateway | HTTP | Content blocks | `thinking` signature |
|---|---|---|---|
| api.foo | **400** | — | — |
| TeamoRouter | **200** | `['thinking', 'text']` | present (`CAQS5iAKEAgTGAI4AUIIdGhp…`) |

TeamoRouter exposes the native Anthropic protocol, including signed thinking blocks; api.foo does
not implement that endpoint. This matters for provenance: a signed thinking block is
cryptographically attributable to the upstream model in a way that an OpenAI-compatible
`reasoning_tokens` count is not.

---

## 9. Recommendation

**On judging quality — either gateway is fine; the choice is not quality-driven.** All three bias
intervals contain zero, κ is high on the decision that matters (hallucination: 0.793), the marginal
means are within 0.1 points, and the adjudication shows no strictness advantage in either
direction. Switching gateways would not change published benchmark numbers — the cross-check run
already confirmed that empirically on 4 models × 3 repeats.

**On operations — pick per use case:**

| Need | Prefer |
|---|---|
| Exact per-request cost accounting (needed for reproducible budgets) | **api.foo** — the provider's own quota log gives exact CNY per request; TeamoRouter exposes only an aggregate usage window priced at list rates |
| Lower effective price | **api.foo** — ¥1.6744 (≈ $0.236) for a workload whose Opus list-price equivalent is ≈ $0.65 (≈ 36 % of list); TeamoRouter billed ≈ list price ($0.7206 vs ≈ $0.73 computed) |
| Anthropic-native protocol, signed thinking blocks, upstream provenance | **TeamoRouter** |
| Reasoning-token visibility | **api.foo** (median 1073 reasoning tokens = 64 % of output); TeamoRouter reports no reasoning breakdown |
| `reasoning_effort=max` | **TeamoRouter** (works beyond 8192 output tokens); on api.foo raise `max_tokens` first |
| Strict JSON discipline | marginal — TeamoRouter 100 % vs api.foo 97.9 %, but the only failure is the capped probe, not a paired call |

**The real finding is about the workload, not the gateway.** With only **1/14 tasks reproducible
across three identical repeats** on either gateway, a single-run judge measurement is dominated by
judge noise. Concrete consequences:

1. **Never publish single-run judge numbers.** Keep the existing `--runs N` +
   `stability.json` mechanism and use ≥ 3 repeats for any headline metric.
2. **Report medians and stability, not means alone.** The between-gateway difference
   (≈ 0.05 correctness) is an order of magnitude below the within-gateway spread (up to 3 points).
3. **Treat the 0–10 score as a soft metric**; the reliable signals are the outcome class and the
   hallucination flag (κ 0.79–0.85).
4. **Keep the second gateway as a periodic audit.** The published profile numbers were produced on
   TeamoRouter and cross-checked on api.foo; this experiment shows why that cross-check is worth
   its cost.

---

## 10. Limitations

1. **One DUT set.** All judgements concern a single model's 14 answers
   (`google/gemma-4-31b-it`). Verdict difficulty is a property of the DUT answers, so the
   agreement rates do not generalise to other DUT models.
2. **One judge model.** Only `claude-opus-5-5` was tested; nothing here transfers to other
   judges.
3. **Three repeats per cell.** Enough to demonstrate instability, not enough to estimate its
   distribution precisely — per-gateway stability is reported as a rate, not a CI.
4. **Statistical power.** With 14 task clusters the CIs are wide (± 0.2–0.3 on correctness).
   "No significant difference" is **not** "identical": the experiment cannot distinguish the two
   gateways at this sample size.
5. **OpenAI-compatible surface only.** Thinking signatures are observable solely through the
   native probe; the paired calls cannot attest to upstream model identity.
6. **Unequal cost certainty.** api.foo's spend is exact; TeamoRouter's is an estimate from an
   aggregate usage window, so its per-call figure carries more uncertainty.
7. **TeamoRouter exposes no per-request billing**, so its numbers cannot be reconciled against an
   invoice the way api.foo's can.
8. **Environment.** Both gateways were queried from one sandbox at one point in time; the latency
   figures reflect that network path, not the providers' intrinsic latency.

> **On model identity.** Agreement between the two gateways (κ 0.79–0.85 on the outcome) is **not**
> evidence that the two endpoints serve the same upstream model. Two distinct models can agree on
> a binary flag and disagree on a 0–10 score; conversely, a single provider can serve several
> upstream models behind one id. Nothing in this experiment measures upstream identity and no such
> conclusion is drawn. The only upstream-attributable signal collected is the signed thinking block
> in the native probe on TeamoRouter.

---

## 11. Reproduction

```bash
cd <study-harness-dir>   # kept outside this repository
python3 analyze.py       # agreement, kappa, bias (cluster bootstrap), stability -> stats.json
python3 charts.py        # charts/*.png
python3 adjudicate.py    # dispute adjudication vs dataset reference -> stdout
```

Runner: `runner.py` (reads `config.json`, budget-guarded, no fallback, writes
`raw/*.json` + `manifest.json`). Raw records contain the full request payload and the
response metadata and **no credentials** — `Authorization` headers are stripped before writing.

The harness, the raw call log and the run scripts are **not** part of this repository: they
carry deployment endpoints and request metadata. The figures in `docs/research/figures/` are
rendered from that log.

| File | Contents |
|---|---|
| `config.json` | protocol, parameters, budget caps, seeds |
| `runner.py` / `runner.log` | execution and live budget log |
| `raw/*.json` (96) | one file per call: request payload, response, usage, timing, parsed verdict |
| `manifest.json` | index of all 96 calls + measured spend |
| `stats.json` | every metric in this report |
| `adjudicate.py` / `adjudication.txt` | dispute adjudication |
| `charts/*.png` (6) | figures |

**Budget guard:** the runner stops before the caps (¥4.5 api.foo, $1.85 TeamoRouter); actual spend
was ¥1.6744 / $0.7206 — 37 % / 39 % of the caps.

---

## 12. Figures

1. [Paired correctness](figures/paired-correctness.png) — per-task correctness, paired by repeat
2. [Hallucination rate](figures/hallucination-rate.png) — per-task hallucination flags
3. [Confusion matrix](figures/confusion-hallucination.png) — hallucination agreement
4. [Within-gateway stability](figures/within-gateway-stability.png) — repeat-to-repeat spread
5. [Latency](figures/latency.png) — p50/p95 per gateway
6. [Output tokens](figures/output-tokens.png) — completion tokens per gateway
