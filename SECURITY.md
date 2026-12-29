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

Please include the affected version or commit, the impact and a minimal
reproduction with sensitive material removed. You should receive an
acknowledgement within a few days. We will work with you on a fix and
coordinated disclosure when appropriate.

## Running untrusted answers

The Go CLI executes model-generated programs. Use a dedicated test machine
without production workloads or cloud credentials. Earlier releases used
host tools directly. Check the version and the matching documentation
before running an old checkout.

The Go validators run generated artifacts in disposable, unprivileged
Linux containers with networking disabled, a read-only root filesystem and
resource limits. Preparation downloads a pinned image, tools, provider
plugins and schemas. Keep [the sandbox cache](sandbox/README.md) separate
from source, credentials and results. Only trusted users should be able to
write to it. Containers reduce exposure but share the host kernel.

The runner needs permission to use Docker for artifact checks. Keep the
daemon and socket outside the sandbox and run the CLI as an ordinary user.
When preparation or Docker access fails, repair the sandbox before retrying.
Use a separate host for workloads you cannot safely isolate.

## Credentials and data

- Provide credentials through a trusted secret manager. The CLI accepts
  `LLM_BENCH_API_KEY` or `OPENAI_API_KEY` for generation. Judges accept
  `LLM_BENCH_JUDGE_API_KEY` and TeamoRouter also accepts `TEAMOROUTER_API_KEY`.
- For OpenRouter generation and TeamoRouter judging, `--keys-stdin` reads
  both credentials directly from a pipe, one line per key. Avoid shell
  tracing, command-line key arguments, temporary key files and echoed input.
- Review the model and judge base URLs before providing any credentials.
  Use HTTPS for remote services and clear hosted provider keys when working
  with an unauthenticated local endpoint.
- Run automated tests with fixtures. Do not expose paid credentials to
  pull requests, model-generated code, validator subprocesses or CI artifacts.
- Models receive task prompts. Judges receive task material and candidate
  answers. Send only data appropriate for both endpoints.
- Treat stored responses, reports and logs as untrusted and potentially
  sensitive. Review them before sharing. Avoid opening generated code in
  environments that automatically execute files or project hooks.
