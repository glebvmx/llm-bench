# Security Policy

## Supported Versions

| Version | Supported |
|---------|-----------|
| 0.1.x   | Yes       |
| < 0.1   | No        |

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Report privately by emailing **glebvmx@gmail.com**, or by opening a private
security advisory if the GitHub repository has that feature enabled.

Include:

- A description of the issue
- Steps to reproduce
- Affected version / commit
- Impact assessment (if known)

You should receive an acknowledgement within a few days. We will work with you
on a fix and coordinated disclosure when appropriate.

## Scope Notes

LLM Bench runs model-generated code through local validators (`go`, `terraform`,
`kubeconform`, `terraform validate`, etc.). Treat generated artifacts as untrusted:

- Prefer an isolated machine or container for full benchmark runs
- Do not point validators at production clusters or cloud accounts
- Keep API keys in the environment (`LLM_BENCH_API_KEY`) or a secret manager; never commit plaintext keys
- Go validation disables cgo (`CGO_ENABLED=0`) and rejects `import "C"`

## Secrets

- The benchmark reads its key from `LLM_BENCH_API_KEY` in the process environment
- Export it in the shell that runs the benchmark, or inject it from a secret manager
- In GitHub Actions, store it as the repository secret `LLM_BENCH_API_KEY`
- The judge backend reads its own key: `LLM_BENCH_JUDGE_API_KEY`, or `TEAMOROUTER_API_KEY`
  when `--judge-backend teamorouter` is used; store it as the repository secret `TEAMOROUTER_API_KEY`
- Never commit plaintext keys, `.env` files or credentials of any kind
