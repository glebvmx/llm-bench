# Offline validators

The default suite runs Go, Terraform and Kubernetes checks in Docker.
Text-only suites and the defensive security profile can run without it.

## Prepare a test host

Use a dedicated Linux/amd64 machine with Docker, Bash, Git, curl, tar,
unzip and GNU coreutils. Run as an ordinary user with access to the local
Docker daemon. If the machine requires noninteractive sudo for Docker,
export `LLM_BENCH_DOCKER_SUDO=1` before preparation, checks and benchmarks.
See the [security policy](../SECURITY.md) before running untrusted answers.

From a matching source checkout, prepare the cache **before supplying API
credentials**. These commands work with a prebuilt CLI and require no Go
installation on the host.

```bash
./install_deps.sh
./install_deps.sh --check
```

The first command runs [prepare.sh](prepare.sh). Initial setup needs network
access to fetch the image by digest, verify tool archives against pinned
SHA-256 values and retrieve schemas at a fixed Git commit. Repeating setup
verifies the existing tools. The second command checks the local image and
tool manifest offline. It does not execute sample answers.

The default cache is `$HOME/.cache/llm-bench/sandbox`. Set
`LLM_BENCH_SANDBOX_DIR` before setup to use a different dedicated directory.
Only trusted users should be able to write there. Keep unrelated files and
secrets out of the cache.

## What gets checked

The runner probes each required validator before generation. An unavailable
sandbox stops the run. The [validation code](../internal/bench/validators.go)
checks every matching block in a response.

| Validator | Offline inputs | Checks |
|---|---|---|
| Go | Go 1.25.6 container image | Format, vet, build and execute with cgo and module downloads disabled. Quicksort also has an output check. |
| Terraform | Terraform 1.9.8, AWS 5.100.0 and 6.13.0, null 3.2.4 | Initialize with the backend disabled, check formatting and validate. A formatting warning alone allows a pass. |
| Kubernetes | Kubeconform 0.6.7 and strict Kubernetes 1.31.0 schemas | Parse YAML, check required fields and validate each document without cluster credentials. |

The Terraform probe initializes AWS and null from the read-only provider
mirror. Custom suites must use available providers and local modules.
A sample ConfigMap exercises both Kubernetes checks.

## Isolation and limits

Each block arrives over stdin in a new container running as UID 65534.
The [sandbox runner](../internal/bench/validators_sandbox.go) disables
networking, drops capabilities, blocks new privileges and uses a read-only
root filesystem with temporary writable storage. The container shares
the host kernel.

- **Input** — up to 2 MiB per response and 16 matching blocks.
- **Resources** — two CPUs, 1536 MiB of memory and 128 processes per container.
- **Time** — 120 seconds per container invocation. The generated Go program
  gets 15 seconds of runtime.
- **Output** — 64 KiB per stream. Excess output fails validation and the
  report shows the truncated stream.

## Exercise the validators

Contributors with the [development toolchain](../CONTRIBUTING.md#development-setup)
can run `make integration` on this host. It prepares dependencies and exercises
the validators and full workflow with fixture responses. A failed environment
check needs repair before a paid run.
