---
name: Bug report
about: Report a crash, unexpected result or incorrect verdict
title: "[bug] "
labels: bug
assignees: ""
---

For a vulnerability, follow [the private reporting process](https://github.com/glebvmx/llm-bench/blob/main/SECURITY.md#reporting-a-vulnerability).

## What happened?

Describe what you expected and what you observed. Did it affect a score,
a validation result or a model request?

## Environment

- CLI version from `./llm-bench --version` or source commit
- Operating system and CPU architecture
- Docker version for validator issues, Go version for source builds
- Model, backend and judge IDs if applicable
- Suite or profile version, task name and repeat number if known

## Reproduction

Give the smallest sequence of steps that shows the problem. Include flags
that affect the run and mention whether it resumed from saved results.
Prefer a synthetic example that needs no paid API calls.

## Evidence

Include the exit code, relevant error text and any comparability notes.
Remove sensitive data. Keep keys, private URLs, raw run directories and
private logs out of the issue.
