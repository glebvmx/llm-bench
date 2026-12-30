# LLM Bench documentation

[Project home](../README.md) · [Interactive results](https://glebvmx.github.io/llm-bench/) · [CLI reference](CLI.md)

## Run your first benchmark

1. [Get started](getting-started.md) with an offline configuration check and a single model.
2. [Choose the model endpoint](models.md) for local inference or a hosted API.
3. [Prepare the sandbox](../sandbox/README.md) for Go, Kubernetes and Terraform checks.
4. [Choose a judge](judges.md) and [configure credentials and costs](CLI.md#credentials-and-costs).
5. [Read the reports](reports.md) and check coverage before comparing scores.

For the three mixture-of-experts models, [preview the batch](CLI.md#moe-models-from-the-freetoken-paper)
before launching either suite. Each model and each profile repeat adds requests.

## Understand a result

| Question | Guide |
|---|---|
| Which answers run through real tools? | [The 70 tasks and validators](benchmark.md) |
| How do pass counts and scores differ? | [Weights, thresholds and ranking](architecture.md#scoring) |
| What counts as a security failure or a refusal? | [Defensive security](profiles/defensive-security.md) |
| Can I compare two saved runs? | [Report compatibility](reports.md#compare-two-runs) |
| How do I repair missing answers without rerunning completed tasks? | [Retry missing evaluations](CLI.md#retry-missing-evaluations) |
| What if Docker, a provider or a validator fails? | [Troubleshooting](troubleshooting.md) |

## Explore the evidence

- [Public measurements](../examples/README.md) document the eight-model comparison, versions and output limits.
- [Research and archives](research/README.md) cover judge reliability and earlier measurements.
- [The versioned dataset](../datasets/defensive-security/1.0.0/README.md) describes task provenance and reference material.

## Develop and maintain

Read the [architecture](architecture.md) for the path from a prompt to a verdict.
The [contribution guide](../CONTRIBUTING.md) covers local development, fixtures and CI.
Use the [security policy](../SECURITY.md) for sensitive reports and the
[release checklist](../RELEASE_CHECKLIST.md) when publishing a new version.
See the [changelog](../CHANGELOG.md) for changes since the last release.
