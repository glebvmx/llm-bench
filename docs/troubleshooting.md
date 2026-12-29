# Troubleshooting

[Documentation](README.md) · [CLI reference](CLI.md) · [Read a report](reports.md)

Keep the original results directory while investigating. Avoid `--fresh`
until you have decided to pay for a new run. A completed command can
still leave gaps in a report.

## Before a run

| Symptom | Check |
|---|---|
| `Missing build/llm-bench` | The checkout wrapper expects the executable under `build/`. Follow [setup](getting-started.md#prepare-the-cli) or use the verified installed binary directly. |
| Unknown flag | Compare `./llm-bench --version` and `./llm-bench test --help` with the [CLI reference](CLI.md). Retry flags require 0.1.4 or later. |
| Docker, provider mirror or schema failure | Run `./install_deps.sh --check` on the dedicated Linux/amd64 host. Review [sandbox setup](../sandbox/README.md) before preparing missing dependencies. |
| Missing model or judge | Check the exact catalog IDs and [API bases](models.md). Supply an independent judge or use `--no-judge` for the main suite. |
| A profile rejects the flags | Remove `--tests` and `--no-judge`. Keep `--runs` at 1 for the main suite. |
| Cannot acquire results lock | Check for an active run using that model or shared budget. Let the writer finish before retrying. |

Use `--check-config` for offline flag and dataset checks. This does not
verify Docker, provider access, saved answers or available credit.

## Service errors

- **HTTP 401 or 403.** Confirm which endpoint failed. Check the selected
  backend, destination and assigned credential without printing the key.
- **HTTP 402 or budget exhausted.** Check the provider's remaining credit
  and key limits. The generator and judge are billed independently.
  [Budget mode](CLI.md#credentials-and-costs) requires room for a whole
  bounded request before sending it.
- **HTTP 429.** Reduce concurrency or wait for the provider limit to reset.
  `--retries` applies only to rate-limited chat requests. Its default is
  two retries.
- **Timeout or connection failure.** Confirm the endpoint and network
  path. Review the per-request `--timeout` setting. If a request may have
  incurred a charge, reconcile its cost first.

## Unsettled cost

If the CLI reports `unconfirmed OpenRouter cost` or
`unsettled OpenRouter request`, stop requests on that budget.

1. Preserve the results, checkpoints and `openrouter-spend.json` in the
   results root. Confirm that no other process is using the same budget.
2. Compare the provider's usage history for the dedicated key with the
   ledger and the last saved answer. `Reserved` is an upper bound for a
   pending request. It does not establish an actual charge.
3. Have the budget owner reconcile the request before resuming. The CLI
   has no automatic repair command. If the charge is uncertain, leave
   the reservation intact and resolve the discrepancy with the provider.

Deleting the ledger or switching roots to bypass a reservation can hide
previous charges.

## Missing results

Look at the saved files before choosing the next command.

| Situation | Next action |
|---|---|
| Interrupted run without a new summary | Repeat the same `test` command with matching settings. Main-suite artifacts may be checked again. A pending profile can resume its saved attempt. |
| Report contains a generation failure, missing verdict or incomplete validation | Add [`--retry-missing`](CLI.md#retry-missing-evaluations) to the original `test` command. |
| Output limit reached without an answer | Keep the original generator limit and add `--retry-missing --retry-max-tokens 32768` if the model supports that cap. A changed limit excludes that series from ranking. |
| Invalid judge JSON | Retry the missing verdict with the same judge settings. Changing the judge configuration requires a separate evaluation. |
| Changed dataset or mismatched files | Restore the original files and configuration. If they are unavailable, use a new experiment with a separate results directory and account for previous spending. |
| Low grade, failed validation or hallucination | This is a completed evaluation. A missing-only retry preserves it. |

Keep the original profile attempt directories and per-task files. A
summary alone cannot restore the run. A completed profile normally
starts another attempt if you repeat `test` without the retry flag.

## No winner

Check `comparable`, `notes` and `scoring_mode` in `benchmark.json`.
For profiles, check `profile_metrics.evaluation` for missing verdicts
across repeats. Profiles report outcomes without an overall winner.

For the main suite, compare the dataset hash, judge ID, backend, judge
configuration fingerprint and throughput reference. Multiple workers,
mixed generation limits, incomplete evaluation or more than 40% perfect
judge grades can exclude a run. See [ranking rules](architecture.md#ranking).

When reporting a bug, share the CLI version, redacted command, task ID and
short error message. Review the [security policy](../SECURITY.md) before
sharing an excerpt. Keep raw prompts, reports, credentials and logs private.
