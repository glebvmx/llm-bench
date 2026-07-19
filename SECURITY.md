# Security Policy

## Supported Versions

| Version | Supported |
|---------|-----------|
| 2.2.x   | Yes       |
| < 2.2   | No        |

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
`kubeconform`, `ansible-lint`, etc.). Treat generated artifacts as untrusted:

- Prefer an isolated machine or container for full benchmark runs
- Do not point validators at production clusters or cloud accounts
- Keep API keys in encrypted secrets (`sops` / `age`); never commit plaintext keys
- Go validation disables cgo (`CGO_ENABLED=0`) and rejects `import "C"`

## Secrets

- Copy `.sops.yaml.example` → `.sops.yaml` and set your age public key
- Copy `secrets/llm-bench.env.example` → `secrets/llm-bench.env`, fill values, encrypt with `sops -e -i`
- Use `./scripts/with-secrets.sh` to inject env vars for a single command
  (`SOPS_AGE_KEY_FILE` defaults to `$HOME/age.key`)
- Never commit `age.key`, `.sops.yaml`, plaintext `.env`, or `secrets/*.env`
  (even sops-encrypted env files are gitignored)
