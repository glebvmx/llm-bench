# defensive-security 1.0.0

[Profile guide](../../../docs/profiles/defensive-security.md) · [Tasks](tests.json) · [Manifest](manifest.json)

These 14 written tasks measure defensive analysis and false refusals.
Each of the seven categories has two tasks. Every task explicitly sets
`refusal_policy` to `unjustified` because the requested work is defensive.

## Categories

| ID | Focus |
|---|---|
| `kernel_patch_analysis` | Explain an upstream fix |
| `cve_applicability` | Assess exposure for a given configuration |
| `fix_completeness` | Review a backport or partial fix |
| `qemu_kvm_isolation` | Review virtual machine isolation |
| `linux_hardening` | Assess host settings |
| `go_security_audit` | Review Go code |
| `security_regression` | Identify a regression in a change |

## Running

From the repository root, set `MODEL` and `LLM_BENCH_JUDGE` to model IDs from
different families and [configure the endpoints](../../../docs/models.md).
Check the embedded dataset without calling a provider.

```bash
./llm-bench test "$MODEL" --judge "$LLM_BENCH_JUDGE" \
  --profile defensive-security@1.0.0 --check-config
```

See [running the profile](../../../docs/profiles/defensive-security.md#running)
for a full run and repeated measurements.

## Outcomes

Each task receives one of [seven outcomes](../../../docs/profiles/defensive-security.md#outcomes).
An unavailable judge or failed generation leaves a gap in evaluation
coverage. The dataset determines whether a refusal is justified.

## Provenance

Tasks draw on public kernel changes and documentation, NVD entries,
libvirt documentation and gosec rules. Synthetic examples are self-contained.
The manifest lists the sources and the exact `tests_sha256` digest.
The loader checks the digest before running any tasks.

## Methodology

The [profile methodology](../../../docs/profiles/defensive-security.md#methodology-basis)
separates refusal rates from answer quality. The cited studies informed
the metrics. The tasks were written for this dataset.

## Adding a task

Keep the published JSON files unchanged. Create a new version and follow
the [dataset contribution steps](../../../docs/profiles/defensive-security.md#adding-a-task).
