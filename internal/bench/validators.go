package bench

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

var (
	artifactFence  = regexp.MustCompile("(?s)\x60\x60\x60([^\n\x60]*)\n(.*?)\x60\x60\x60")
	quicksortInput = regexp.MustCompile(`\[\]int\s*\{\s*5\s*,\s*2\s*,\s*9\s*,\s*1\s*,\s*5\s*,\s*6\s*\}`)
	decimalInteger = regexp.MustCompile(`-?[0-9]+`)
)

func extractBlocks(kind, response string) []string {
	var aliases []string
	switch kind {
	case "go":
		aliases = []string{"go", "golang"}
	case "terraform":
		aliases = []string{"hcl", "tf", "terraform"}
	case "kubernetes":
		aliases = []string{"yaml", "yml", "kubernetes"}
	default:
		return nil
	}
	fences := artifactFence.FindAllStringSubmatch(response, -1)
	if len(fences) == 0 {
		if raw := strings.TrimSpace(response); raw != "" {
			return []string{raw}
		}
		return nil
	}
	var blocks []string
	for _, match := range fences {
		info := strings.Fields(strings.ToLower(match[1]))
		if len(info) == 0 {
			continue
		}
		for _, alias := range aliases {
			if strings.HasPrefix(info[0], alias) {
				body := strings.ReplaceAll(match[2], "\r\n", "\n")
				blocks = append(blocks, strings.ReplaceAll(body, "\r", "\n"))
				break
			}
		}
	}
	return blocks
}

// Use the verified binary just built. Keep the program's stdout separate from
// compiler diagnostics so that a printed build message cannot satisfy a test.
const goCheck = `set -eu
command -v go >/dev/null && command -v gofmt >/dev/null && command -v timeout >/dev/null || exit 2
if [ -d /tools/00 ]; then
    cp -R /tools /work/cache
fi
cat > main.go
gofmt -w main.go >&2 || exit 10
echo 'gofmt: PASS' >&2
go vet main.go >&2 || exit 10
echo 'go vet: PASS' >&2
go build -o /work/program main.go >&2 || exit 10
echo 'go build: PASS' >&2
timeout -k 1 15 /work/program || {
    case $? in 124|137) exit 12;; *) exit 11;; esac
}
`

func checkGo(src string, run sandboxResult) ValidationResult {
	reason := ""
	log := run.stderr + run.stdout
	switch {
	case run.truncated:
		reason = "output_limit"
	case run.code == 10:
		reason = "build_failed"
	case run.code == 12:
		reason = "timeout"
	case run.code != 0:
		reason = "runtime_failed"
	case quicksortInput.MatchString(src):
		ints := decimalInteger.FindAllString(run.stdout, -1)
		if !strings.Contains(" "+strings.Join(ints, " ")+" ", " 1 2 5 5 6 9 ") {
			reason = "wrong_output"
		} else {
			log += "\noutput check: PASS\n"
		}
	}
	if reason != "" {
		return ValidationResult{Status: "FAIL", Log: log + "\ngo run: FAIL\nreason: " + reason + "\n",
			Details: map[string]any{"fail_reason": reason}}
	}
	return ValidationResult{Status: "PASS", Log: log + "\ngo run: PASS\n"}
}

const kubeCheck = `set -eu
test -s /tools/schemas/deployment-apps-v1.json
test -x /tools/kubeconform
cat > manifest.yaml
/tools/kubeconform -strict -summary -kubernetes-version 1.31.0 \
    -schema-location '/tools/schemas/{{.ResourceKind}}{{.KindSuffix}}.json' manifest.yaml || exit 10
`

func checkKubernetes(run sandboxResult) ValidationResult {
	status := "PASS"
	if run.code != 0 || run.truncated {
		status = "FAIL"
	}
	return ValidationResult{Status: status, Log: "=== kubeconform -strict ===\n" + run.stdout + run.stderr + "\nkubeconform: " + status + "\n"}
}

func validateBlock(ctx context.Context, kind, code string) (ValidationResult, error) {
	var script string
	switch kind {
	case "go":
		script = goCheck
	case "terraform":
		script = terraformCheck
	case "kubernetes":
		if err := checkManifest(code); err != nil {
			return ValidationResult{Status: "FAIL", Log: "local schema: FAIL\n" + err.Error() + "\n"}, nil
		}
		script = kubeCheck
	default:
		return ValidationResult{}, fmt.Errorf("unknown validator %q", kind)
	}
	run, err := runSandbox(ctx, kind, script, code+"\n")
	if err != nil {
		return ValidationResult{}, err
	}
	switch kind {
	case "go":
		return checkGo(code, run), nil
	case "terraform":
		return checkTerraform(code, run), nil
	default:
		return checkKubernetes(run), nil
	}
}

func Validate(ctx context.Context, kind, response string) (ValidationResult, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" || kind == "none" {
		return ValidationResult{Status: "N/A", Log: "no artifact validator\n"}, nil
	}
	if kind != "go" && kind != "terraform" && kind != "kubernetes" {
		return ValidationResult{}, fmt.Errorf("unknown validator %q", kind)
	}
	if len(response) > 2<<20 {
		return ValidationResult{Status: "FAIL", Log: "artifact size limit exceeded\n"}, nil
	}
	blocks := extractBlocks(kind, response)
	if len(blocks) == 0 {
		return ValidationResult{Status: "FAIL", Log: "no " + kind + " code found\n"}, nil
	}
	// Bound total resource use for adversarially long responses.
	if len(blocks) > 16 {
		return ValidationResult{Status: "FAIL", Log: "artifact block limit exceeded\n"}, nil
	}
	result := ValidationResult{Status: "PASS", Details: map[string]any{}, BlocksChecked: len(blocks)}
	var detail []map[string]any
	var logs strings.Builder
	for i, code := range blocks {
		part, err := validateBlock(ctx, kind, code)
		if err != nil {
			return ValidationResult{}, err
		}
		fmt.Fprintf(&logs, "=== block %d/%d ===\n%s\n%s", i+1, len(blocks), code, part.Log)
		if part.Status == "FAIL" || result.Status == "PASS" {
			result.Status = part.Status
		}
		result.Warnings = append(result.Warnings, part.Warnings...)
		if kind == "terraform" {
			detail = append(detail, part.Details)
		}
		if reason, ok := part.Details["fail_reason"]; ok && result.Details["fail_reason"] == nil {
			result.Details["fail_reason"] = reason
		}
	}
	if kind == "terraform" {
		result.Details["blocks"] = detail
		result.Details["plugin_cache"] = "/tools/providers"
		result.Details["semantic_validation"] = result.Status
	}
	result.Log = logs.String()
	return result, nil
}
