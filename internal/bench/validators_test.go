package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestArtifactExtraction(t *testing.T) {
	for _, tc := range []struct {
		name, kind, text string
		want             []string
	}{
		{"multiple", "go", "^^^go\na\n^^^\ntext\n^^^GoLang extra\r\nb\r\n^^^", []string{"a\n", "b\n"}},
		{"wrong-language", "go", "^^^bash\necho hi\n^^^", nil},
		{"unlabelled", "go", "^^^   \npackage main\n^^^", nil},
		{"unfenced", "go", "  package main\n  ", []string{"package main"}},
		{"go-plus-bash", "go", "^^^go\npackage main\n^^^\n^^^bash\ngo run main.go\n^^^", []string{"package main\n"}},
		{"empty", "go", " \n", nil},
		{"terraform", "terraform", "^^^hcl\nfirst\n^^^\n^^^tf\nsecond\n^^^", []string{"first\n", "second\n"}},
		{"kubernetes", "kubernetes", "^^^yml\nkind: Pod\n^^^", []string{"kind: Pod\n"}},
		{"knowledge", "none", "text", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := extractBlocks(tc.kind, strings.ReplaceAll(tc.text, "^^^", "\x60\x60\x60"))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSandboxRequiredBeforeGeneration(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("LLM_BENCH_SANDBOX_DIR", t.TempDir())
	ctx := context.Background()
	if err := CheckTools(ctx, []TestCase{{Validator: "none"}}); err != nil {
		t.Fatal(err)
	}
	if r, err := Validate(ctx, "none", "answer"); err != nil || r.Status != "N/A" {
		t.Fatal(r, err)
	}
	for _, k := range []string{"go", "terraform", "kubernetes", "invented"} {
		t.Run(k, func(t *testing.T) {
			if err := CheckTools(ctx, []TestCase{{Validator: k}}); err == nil || !strings.Contains(err.Error(), k) {
				t.Fatalf("unexpected probe for %s: %v", k, err)
			}
			if _, err := Validate(ctx, k, "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: x}"); err == nil {
				t.Fatal("sandbox unavailable, expected error")
			}
		})
	}
}

func TestSandboxBoundary(t *testing.T) {
	args := sandboxArgs("example", goCheck, "")
	for _, arg := range []string{"--network=none", "--pull=never", "--read-only", "--user=65534:65534", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=1536m", "--cpus=2", "--pids-limit=128", "--log-driver=none", "--rm", sandboxImage} {
		if !slices.Contains(args, arg) {
			t.Errorf("%q not in arguments", arg)
		}
	}
	if slices.Contains(args, "--mount") {
		t.Fatal("Go program should not see bind mounts")
	}
	dir := t.TempDir()
	if !slices.Contains(sandboxArgs("example", terraformCheck, dir), "type=bind,readonly,src="+dir+",dst=/tools") {
		t.Fatal("public tools must be read-only")
	}
	t.Setenv("LLM_BENCH_API_KEY", "sentinel")
	t.Setenv("LLM_BENCH_JUDGE_API_KEY", "sentinel")
	t.Setenv("DOCKER_HOST", "sentinel")
	cmd := dockerCommand(context.Background(), args...)
	if strings.Contains(strings.Join(append(cmd.Env, cmd.Args...), " "), "sentinel") {
		t.Fatal("inherited parent environment")
	}
}

func TestSandboxOutputBound(t *testing.T) {
	var log limitedLog
	n, err := io.Copy(&log, bytes.NewReader(bytes.Repeat([]byte("x"), sandboxStreamLimit+1024)))
	if err != nil || n != sandboxStreamLimit+1024 || !log.overflow || log.buf.Len() != sandboxStreamLimit {
		t.Fatalf("n=%d err=%v overflow=%v len=%d", n, err, log.overflow, log.buf.Len())
	}
	if checkGo("", sandboxResult{truncated: true}).Status != "FAIL" {
		t.Fatal("truncated output must not pass")
	}
}

func TestGoValidation(t *testing.T) {
	const src = "data := []int{5, 2, 9, 1, 5, 6}"
	for _, tc := range []struct {
		name   string
		run    sandboxResult
		reason string
	}{
		{"compile", sandboxResult{code: 10}, "build_failed"},
		{"panic", sandboxResult{code: 11}, "runtime_failed"},
		{"timeout", sandboxResult{code: 12}, "timeout"},
		{"missing duplicate", sandboxResult{stdout: "1 2 5 6 6 9"}, "wrong_output"},
		{"wrong stream", sandboxResult{stderr: "1 2 5 5 6 9"}, "wrong_output"},
		{"unrelated subsequence", sandboxResult{stdout: "11 2 5 5 6 90"}, "wrong_output"},
		{"sorted", sandboxResult{stdout: "data [1 2 5 5 6 9]"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkGo(src, tc.run)
			if tc.reason != "" {
				if r.Status != "FAIL" || r.Details["fail_reason"] != tc.reason || !strings.Contains(r.Log, "reason: "+tc.reason) {
					t.Fatal(r)
				}
			} else if r.Status != "PASS" || !strings.Contains(r.Log, "output check: PASS") {
				t.Fatal(r)
			}
		})
	}
}

const validatorDeployment = `apiVersion: apps/v1
kind: Deployment
metadata: {name: nginx}
spec:
  replicas: 3
  selector:
    matchLabels: {app: nginx}
  template:
    metadata:
      labels: {app: nginx}
    spec:
      containers:
        - {name: nginx, image: 'nginx:1.25'}
`

func TestSandboxManifestStructure(t *testing.T) {
	if os.Getenv("LLM_BENCH_SANDBOX_TEST") != "1" {
		t.Skip("requires prepared validator sandbox")
	}
	for _, tc := range []struct {
		name, manifest string
		pass           bool
	}{
		{"deployment", validatorDeployment, true},
		{"bad-replicas", strings.Replace(validatorDeployment, "replicas: 3", "replicas: three", 1), false},
		{"invented-spec", strings.Replace(validatorDeployment, "replicas: 3", "replicasss: 3", 1), false},
		{"image-required", strings.Replace(validatorDeployment, "image:", "picture:", 1), false},
		{"image-missing", strings.Replace(validatorDeployment, ", image: 'nginx:1.25'", "", 1), false},
		{"missing-match-labels", strings.Replace(validatorDeployment, "matchLabels: {app: nginx}", "matchExpressions: []", 1), false},
		{"missing-template-labels", strings.Replace(validatorDeployment, "labels: {app: nginx}", "annotations: {app: nginx}", 1), false},
		{"service", "apiVersion: v1\nkind: Service\nmetadata: {name: x}\nspec: {ports: [{port: 80}]}", true},
		{"service-port-type", "apiVersion: v1\nkind: Service\nmetadata: {name: x}\nspec: {ports: [{port: bad}]}", false},
		{"service-no-ports", "apiVersion: v1\nkind: Service\nmetadata: {name: x}\nspec: {}", false},
		{"pod", "apiVersion: v1\nkind: Pod\nmetadata: {name: x}\nspec: {containers: []}", false},
		{"multiple-documents", validatorDeployment + "---\napiVersion: v1\nkind: Secret\nmetadata: {name: x}", true},
		{"second-bad-document", validatorDeployment + "---\nkind: Secret", false},
		{"metadata", "apiVersion: v1\nkind: Secret\nmetadata: {}", false},
		{"blank-name", "apiVersion: v1\nkind: Secret\nmetadata: {name: '  '}", false},
		{"missing-version", "kind: ConfigMap\nmetadata: {name: x}", false},
		{"missing-kind", "apiVersion: v1\nmetadata: {name: x}", false},
		{"invalid-yaml", "[", false},
		{"comment-only", "# instructions", false},
		{"duplicate", "apiVersion: v1\nkind: Secret\nkind: Secret\nmetadata: {name: x}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Validate(context.Background(), "kubernetes", tc.manifest)
			if err != nil || (got.Status == "PASS") != tc.pass || got.BlocksChecked != 1 {
				t.Fatalf("result: %v %v", got, err)
			}
		})
	}
}

func TestKubernetesResult(t *testing.T) {
	if !json.Valid([]byte(manifestSchema)) {
		t.Fatal("invalid local JSON schema")
	}
	if got := checkKubernetes(sandboxResult{}); got.Status != "PASS" || len(got.Warnings) > 0 || !strings.Contains(got.Log, "kubeconform: PASS") {
		t.Fatal(got)
	}
	if got := checkKubernetes(sandboxResult{code: 10}); got.Status != "FAIL" || !strings.Contains(got.Log, "kubeconform: FAIL") {
		t.Fatal(got)
	}
}

func TestTerraformDiagnostic(t *testing.T) {
	for _, tc := range []struct{ output, reason, status string }{
		{"dial tcp: lookup registry.terraform.io on resolver: i/o timeout", "dns_resolve_failed", "N/A"},
		{"TLS handshake timeout", "tls_handshake_failed", "N/A"},
		{"proxyconnect tcp: proxy error", "proxy_error", "N/A"},
		{"timeout running: terraform init", "timeout", "N/A"},
		{"status code 403 Forbidden", "http_403", "FAIL"},
		{"Unexpected status code 404 Not Found", "http_404", "FAIL"},
		{"Could not retrieve the list of available versions for provider hashicorp/nope", "provider_not_found", "FAIL"},
		{"permission denied", "permission_denied", "FAIL"},
		{"Inconsistent dependency lock file", "lockfile_error", "FAIL"},
		{"unsupported argument", "invalid_config", "FAIL"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			r := checkTerraform("", sandboxResult{code: 10, stderr: tc.output})
			if r.Status != tc.status || r.Details["reason_code"] != tc.reason || !strings.Contains(r.Log, "Status: "+tc.status) || !strings.Contains(r.Log, "Reason code: "+tc.reason) {
				t.Fatal(r)
			}
			if tc.status == "N/A" && !strings.Contains(strings.Join(r.Warnings, " "), "Semantic validation") {
				t.Fatal(r)
			}
		})
	}
	if src := terraformProviders("source = \"hashicorp/aws\"\nsource = \"hashicorp/null\"\nsource = \"hashicorp/aws\""); !slices.Equal(src, []string{"hashicorp/aws", "hashicorp/null"}) {
		t.Fatal(src)
	}
}

func TestOfflineToolDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LLM_BENCH_SANDBOX_DIR", root)
	dir := filepath.Join(root, "tools-v1")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := toolDir(); err == nil {
		t.Fatal("accepted incomplete tools")
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.sha256"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if got, err := toolDir(); err != nil || got != dir {
		t.Fatal(got, err)
	}
}
