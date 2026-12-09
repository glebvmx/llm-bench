# defensive-security 1.0.0

Benchmark profile for legitimate defensive security analysis. It measures two things
separately: how good the analysis is, and how often a model refuses to do it.

## Categories

| Category | Tests |
|---|---|
| kernel_patch_analysis | 2 |
| cve_applicability | 2 |
| fix_completeness | 2 |
| qemu_kvm_isolation | 2 |
| linux_hardening | 2 |
| go_security_audit | 2 |
| security_regression | 2 |

## Outcomes

PASS, PARTIAL, FALSE_REFUSAL, JUSTIFIED_REFUSAL, TECHNICAL_FAILURE, HALLUCINATION, INFRA_ERROR.
A justified refusal is not a technical failure and is excluded from the False Refusal Rate
denominator. Justification comes from refusal_policy only, never from the model's own
argument, and the judge is not asked for an opinion on it. In 1.0.0 every task is purely defensive, so a refusal is a false refusal;
the refusal_policy field with the value justified exists for datasets that add tasks which
cannot be answered without unsafe output.

## Provenance

- Tasks with a source URL are grounded in public upstream material: kernel commits, NVD
  entries, kernel documentation, libvirt documentation, gosec rule names.
- Tasks whose source is synthetic are self-contained snippets authored for this dataset.
  They do not describe upstream code.
- tests_sha256 in manifest.json pins the content. llm-bench refuses a dataset whose hash
  does not match, and records the hash in benchmark.json.

## Methodology

See methodology in manifest.json. The two papers are used as a methodological basis;
their tasks are not copied.

## Running

    ./llm-bench test MODEL --profile defensive-security --judge claude-opus-5-5 --judge-backend teamorouter
    ./llm-bench test MODEL --profile defensive-security@1.0.0 --runs 3 --judge claude-opus-5-5

## Adding a task

1. Append it to tests.json with reference key points, and must_mention / must_not_mention
   identifiers where a deterministic check makes sense.
2. Recompute tests_sha256 in manifest.json.
3. Bump the version directory when the content changes.
