# Security policy

## Supported versions

The supported release series is **0.1.x**. Versions earlier than 0.1 are
unsupported. Check the documentation for your exact checkout. Earlier
runners used host tools directly.

## Reporting a vulnerability

Email **glebvmx@gmail.com** or use a private GitHub security advisory if
the repository offers one. Please **do not open a public issue**.

Include the affected version or commit, the impact and a minimal reproduction
with sensitive material removed. Expect an acknowledgement within a few
days. We will work with you on a fix and coordinated disclosure when appropriate.

## Running untrusted answers

The Go CLI builds and executes model-generated programs. Use a dedicated
test host without production workloads or cloud credentials. Containers
share the host kernel. Move workloads to a separate host if you cannot
isolate them safely.

- Run the CLI as an ordinary user. Docker access grants substantial control
  over the host. Keep the daemon socket outside the validator containers.
- [Prepare the sandbox](sandbox/README.md) before supplying credentials.
  Only trusted users should be able to write to the cache of pinned tools,
  plugins and schemas. Keep the cache separate from source and results.
- Validators use disposable, unprivileged Linux containers with networking
  disabled, a read-only root filesystem and resource limits. If preparation
  or Docker access fails, repair the sandbox before retrying.

## Credentials and data

1. Check both endpoints. Use HTTPS for remote services and clear hosted
   credentials before connecting to an unauthenticated local server.
   The model receives task prompts. The judge also receives the candidate
   answer and task material. Use inputs suitable for both services.
2. Supply secrets through a trusted secret manager. Use `LLM_BENCH_API_KEY`
   for generation and `LLM_BENCH_JUDGE_API_KEY` for judging. Review
   [credential fallback and endpoint restrictions](docs/CLI.md#credentials-and-costs).
   On supported endpoints, `--keys-stdin` accepts two lines from a pipe,
   generation key first. Disable shell tracing. Keep keys out of arguments,
   temporary files, echoed input and prompts.
3. Use fixtures for automated checks. Keep credentials out of pull requests,
   validator processes, generated code and CI artifacts.
4. Treat reports, responses and logs as untrusted and potentially sensitive.
   Review aggregate results before sharing. Never publish private logs or
   raw run directories. Avoid opening generated files in environments that
   execute code or project hooks automatically.
