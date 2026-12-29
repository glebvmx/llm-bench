package bench

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Keep in sync with sandbox/prepare.sh. The daemon must already have the image.
// Validation never fetches tools, modules, images, schemas or provider plugins.
const sandboxImage = "golang@sha256:3c6d396d2248ce87bf47a45a418d44f899b27c225dcc34acf57a219ee850c375"
const sandboxStreamLimit = 64 << 10

type limitedLog struct {
	buf      bytes.Buffer
	overflow bool
}

func (b *limitedLog) Write(p []byte) (int, error) {
	n := len(p)
	if n > sandboxStreamLimit-b.buf.Len() {
		b.overflow = true
		p = p[:sandboxStreamLimit-b.buf.Len()]
	}
	_, err := b.buf.Write(p)
	return n, err
}

func dockerCommand(ctx context.Context, args ...string) *exec.Cmd {
	// sudo may reset HOME and DOCKER_CONFIG. An explicit empty configuration
	// also prevents the daemon client from injecting configured proxy secrets.
	args = append([]string{"--config=/nonexistent"}, args...)
	executable := "docker"
	if os.Getenv("LLM_BENCH_DOCKER_SUDO") == "1" {
		executable = "sudo"
		args = append([]string{"-n", "docker"}, args...)
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	// In particular, do not pass the model client's API keys, DOCKER_HOST, or
	// its Docker configuration to the Docker CLI or any credential helper.
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/nonexistent", "DOCKER_CONFIG=/nonexistent"}
	cmd.WaitDelay = 3 * time.Second
	return cmd
}

func sandboxRoot() (string, error) {
	root := os.Getenv("LLM_BENCH_SANDBOX_DIR")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".cache", "llm-bench", "sandbox")
	}
	return filepath.Abs(root)
}

func toolDir() (string, error) {
	root, err := sandboxRoot()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, "tools-v1")
	stat, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("run sandbox/prepare.sh first: %w", err)
	}
	if !stat.IsDir() || strings.ContainsAny(path, ",\r\n") {
		return "", fmt.Errorf("invalid sandbox tools directory %q", path)
	}
	if _, err := os.Stat(filepath.Join(path, "manifest.sha256")); err != nil {
		return "", fmt.Errorf("missing sandbox tool manifest: %w", err)
	}
	return path, nil
}

type sandboxResult struct {
	code           int
	stdout, stderr string
	elapsed        time.Duration
	truncated      bool
}

func sandboxArgs(name, script, dir string) []string {
	args := []string{"run", "--rm", "--name", name, "--pull=never", "--platform=linux/amd64",
		"--network=none", "--read-only", "--user=65534:65534", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--pids-limit=128", "--cpus=2",
		"--memory=1536m", "--memory-swap=1536m", "--ulimit=nofile=256:256",
		"--ulimit=core=0:0", "--log-driver=none", "--tmpfs=/tmp:rw,noexec,nosuid,nodev,size=32m,mode=1777",
		"--tmpfs=/work:rw,exec,nosuid,nodev,size=768m,mode=1777", "--workdir=/work",
		"--env=HOME=/work", "--env=TMPDIR=/work", "--env=GOMAXPROCS=2", "--env=GOCACHE=/work/cache",
		"--env=CGO_ENABLED=0", "--env=GOPROXY=off", "--env=GOTOOLCHAIN=local", "--env=GOFLAGS=-mod=readonly",
		"--env=CHECKPOINT_DISABLE=1", "--env=TF_IN_AUTOMATION=1"}
	if dir != "" {
		args = append(args, "--mount", "type=bind,readonly,src="+dir+",dst=/tools")
	}
	return append(args, "--interactive", "--entrypoint=/bin/sh", sandboxImage, "-c", script)
}

// Only the preselected script becomes an argument. Model text is opaque stdin.
// A unique name lets cancellation stop the container even after the CLI dies.
func runSandbox(ctx context.Context, kind, script, input string) (sandboxResult, error) {
	var result sandboxResult
	var dir string
	if kind == "go" {
		if root, err := sandboxRoot(); err == nil && !strings.ContainsAny(root, ",\r\n") {
			seed := filepath.Join(root, "stdlib-1.25.6")
			if stat, err := os.Lstat(seed); err == nil && stat.IsDir() {
				dir = seed
			}
		}
	} else {
		var err error
		dir, err = toolDir()
		if err != nil {
			return result, err
		}
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return result, err
	}
	name := "llm-bench-" + hex.EncodeToString(id[:])
	limit, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := dockerCommand(limit, sandboxArgs(name, script, dir)...)
	cmd.Stdin = strings.NewReader(input)
	var out, diag limitedLog
	cmd.Stdout, cmd.Stderr = &out, &diag
	start := time.Now()
	err := cmd.Run()
	result.elapsed = time.Since(start)
	result.stdout, result.stderr = out.buf.String(), diag.buf.String()
	result.truncated = out.overflow || diag.overflow
	if err == nil {
		return result, nil
	}
	if limit.Err() != nil || errors.Is(err, exec.ErrWaitDelay) {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_ = dockerCommand(cleanup, "rm", "-f", name).Run()
		if limit.Err() != nil {
			return result, fmt.Errorf("%s sandbox: %w", kind, limit.Err())
		}
		return result, err
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return result, fmt.Errorf("%s sandbox: %w", kind, err)
	}
	result.code = exit.ExitCode()
	// Only codes from our fixed wrappers are ordinary validation failures.
	if result.code < 10 || result.code > 12 {
		return result, fmt.Errorf("%s sandbox exited %d: %.1024s", kind, result.code, strings.TrimSpace(result.stderr))
	}
	return result, nil
}

// CheckTools runs before the first paid request. Text-only tasks need no daemon.
func CheckTools(ctx context.Context, cases []TestCase) error {
	checked := map[string]bool{}
	for _, c := range cases {
		kind := c.Validator
		if kind == "" || kind == "none" || checked[kind] {
			continue
		}
		var probe, input string
		const verifyTools = "set -eu\n(cd /tools && sha256sum --quiet -c manifest.sha256)\n"
		switch kind {
		case "go":
			probe = "command -v go && command -v gofmt && command -v timeout && go version"
		case "terraform":
			probe = verifyTools + terraformInit
			input = terraformProbe
		case "kubernetes":
			probe = verifyTools + kubeCheck
			input = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: probe}\n"
		default:
			return fmt.Errorf("unknown validator %q", kind)
		}
		result, err := runSandbox(ctx, kind, probe, input)
		if err != nil {
			return fmt.Errorf("required %s sandbox unavailable (run sandbox/prepare.sh): %w", kind, err)
		}
		if result.code != 0 {
			return fmt.Errorf("%s sandbox preflight failed: %.1024s", kind, strings.TrimSpace(result.stderr+"\n"+result.stdout))
		}
		checked[kind] = true
	}
	return nil
}
