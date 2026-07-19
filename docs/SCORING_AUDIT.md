# Audit report: LLM Bench scoring system

Date: 2026-07-18  
Scope: judge, parser, validators, scoring, report, compare  
Method: code review + historical artifacts + live negative/adversarial probes + unit tests  
Trust score: **3/10 before fixes → 6/10 after first harden → ~7.5/10 after v2.1.0 fixes**

CLI: [`llm-bench`](CLI.md) (`./llm-bench test|judge|compare|smoke`).

---

## v2.1.0 fixes (production hardening)

| ID | Issue | Fix |
|----|-------|-----|
| C1 | K8s `--validate=false` + regex fallback → false PASS | PyYAML parse + local schema for Deployment/Service/Pod/ConfigMap; kubectl without `--validate=false`; unknown kinds FAIL offline |
| C2 | Judge parser took first `{...}` (injection / `<think>` leak) | Strip `<think>`; prefer **last** verdict-shaped JSON |
| C3 | Cap skipped on validator `N/A` | Cap score ≤5 when status is N/A |
| C4 | Same-family judge allowed | Blocked by default; `--allow-same-family-judge` / env override |
| H1 | Knowledge floor 10 | Score scale 0–10; empty → 0 |
| H2 | Judge parse fail → silent drop | Forced verdict score 0 (`judge failure`) |
| H3 | `--no-judge` Final 100 | Incomplete finals capped at 80; `comparable` flag |
| H5 | PASS if judge ≥4 | Threshold raised to 5; reasoning without judge → FAIL |
| H6 | No default timeout | Default 300s |
| H7 | TF fmt style = FAIL | fmt is WARN; network init → N/A |
| M2 | Go cgo RCE surface | `CGO_ENABLED=0`; reject `import "C"` |
| M4 | Wrong-language fence fallback | No fallback to unrelated fences |
| M6 | `hallucination=true` ignored | Cap score ≤3 |
| M8 | Path traversal in names | `sanitize_test_name` / basename |
| L1 | Thin unit tests | 45 tests covering adversarial cases |

Remaining for ≥8/10: multi-judge median, private hold-out suite, provider mirror for Terraform offline.

**v2.1.x validator hardening:** kubeconform offline OpenAPI (required sandbox tool); ansible-lint required via `install_deps.sh` / `requirements.txt`.

**v2.2.0 objective-first refactor:** judge is a last resort — artifact validators (go/terraform/kubernetes/ansible) never invoke the judge; their result mirrors the tool status (PASS/FAIL/N/A). Knowledge score is computed only over `validator: none` text tests. Judge-derived rows removed from compare; report.md contains full prompt, full response, extracted blocks, and the complete validation stdout/stderr (nothing truncated). This eliminates judge bias from Validation entirely and cuts judge token usage roughly in half.

**Sandbox toolchain (required):** go, terraform, kubectl, kubeconform, ansible-playbook, ansible-lint. Missing binaries abort the run (`Required tool not found:`) — no optional/fallback/N/A degradation for absent tools.

---

## Verdict

**Can you trust the benchmark for model comparison?**

Use only runs with `comparable: true`, a **cross-family** judge (preferably a
strong OpenRouter / frontier model), and healthy `validator_coverage`. A weak
local judge undermines Knowledge comparability even when `comparable: true`.
Historical pre-2.1.0 results are **not** comparable to new runs.
