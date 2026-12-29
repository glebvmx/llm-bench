# Offline validators

Install Docker, Bash, Git, curl, tar, unzip and GNU coreutils on a dedicated
Linux/amd64 test host. Run the following from the repository root before
providing model credentials.

```sh
bash sandbox/prepare.sh
LLM_BENCH_SANDBOX_TEST=1 go test -timeout 10m ./internal/bench -run TestSandboxIntegration
```

If this host is set up for noninteractive Docker access through sudo, export
`LLM_BENCH_DOCKER_SUDO=1` before both commands and the benchmark. Access to the
Docker daemon grants substantial control over the host. Keep that access
outside the containers. The benchmark never needs to run as root.

Preparation fetches the Linux/amd64 Go 1.25.6 image by digest, verifies release
archives against pinned SHA-256 values, and fetches Kubernetes 1.31.0 strict
schemas at a fixed Git commit. Repeating preparation checks the installed tools.
The default directory is `$HOME/.cache/llm-bench/sandbox`. Set
`LLM_BENCH_SANDBOX_DIR` to use a different dedicated, trusted directory.
Never store API keys or unrelated files in this cache.

The validators start a disposable container per code block. They pass model
output through stdin. Each container runs with UID 65534, no network, a
read-only root filesystem, no added privileges or capabilities, a writable
tmpfs, two CPUs, 1536 MiB of memory and up to 128 processes. Each command has
a 120-second deadline. A missing Docker daemon or tool stops the benchmark
before generation. Profiles and text-only suites can run without Docker.

* Go runs gofmt, vet, build and the compiled binary with cgo and module downloads
  disabled. Runtime is limited to 15 seconds. The quicksort task has an extra
  output check.
* Terraform 1.9.8 uses a read-only filesystem mirror of hashicorp/aws 5.100.0
  and 6.13.0 plus hashicorp/null 3.2.4. Validation runs init with the backend
  disabled, fmt and validate. Before generation, the sandbox runs an offline
  init with AWS and null using the same CLI config and mirror. A formatting
  warning alone does not fail a test.
  Custom suites must use the available providers. Remote modules and unknown
  provider sources cannot be installed during validation.
* Kubernetes parses YAML only inside the container. Kubeconform 0.6.7 checks
  each document against the suite's required fields and then against the
  strict Kubernetes schemas. A sample ConfigMap exercises both checks before
  generation. No kubeconfig or cluster access is required.

Each artifact may contain up to 16 matching blocks and 2 MiB of source text.
Output over 64 KiB on either stream fails validation and is truncated in
the report. Keep API and judge credentials out of both the sandbox directory
and the model's input.
