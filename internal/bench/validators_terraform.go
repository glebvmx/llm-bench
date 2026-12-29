package bench

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The directory has the unpacked filesystem-mirror layout. Do not add a direct
// installation method, even on a machine with registry access.
const terraformInit = `set -eu
test -x /tools/terraform
test -d /tools/providers
cat > main.tf
export TF_CLI_CONFIG_FILE=/work/config.tfrc
cat > config.tfrc <<'EOF'
provider_installation {
  filesystem_mirror {
    path = "/tools/providers"
  }
}
EOF
echo '### Init'
/tools/terraform init -input=false -backend=false -no-color || exit 10
echo 'Status: PASS'
`

// A version check alone cannot detect a broken CLI config or mirror.
const terraformProbe = `terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "5.100.0" }
    null = { source = "hashicorp/null", version = "3.2.4" }
  }
}
`

const terraformCheck = terraformInit + `
echo '### Fmt'
warn=0
/tools/terraform fmt -check -no-color main.tf || warn=1
if [ "$warn" = 1 ]; then
    echo 'Status: WARN'
    /tools/terraform fmt -no-color main.tf >/dev/null || exit 11
else
    echo 'Status: PASS'
fi
echo '### Validate'
/tools/terraform validate -no-color || exit 11
if [ "$warn" = 1 ]; then exit 12; fi
`

var terraformSource = regexp.MustCompile(`(?i)source\s*=\s*["']([^"']+)["']`)

func terraformProviders(code string) []string {
	providers := []string{}
	for _, match := range terraformSource.FindAllStringSubmatch(code, -1) {
		if !slices.Contains(providers, match[1]) {
			providers = append(providers, match[1])
		}
	}
	return providers
}

func terraformProblem(output string) (string, bool) {
	lower := strings.ToLower(output)
	has := func(patterns ...string) bool {
		for _, p := range patterns {
			if strings.Contains(lower, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("timeout running:"):
		return "timeout", true
	case has("no such host", "temporary failure in name resolution") || (has("lookup ") && has("i/o timeout")):
		return "dns_resolve_failed", true
	case has("tls handshake", "certificate error", "x509:"):
		return "tls_handshake_failed", true
	case has("proxyconnect", "proxy error", "407 proxy"):
		return "proxy_error", true
	case has("403 forbidden", "status code 403"):
		return "http_403", false
	case has("404 not found", "status code 404"):
		return "http_404", false
	case has("permission denied", "read-only file system"):
		return "permission_denied", false
	case has("dial tcp", "connection refused", "network is unreachable", "connection reset", "i/o timeout"):
		return "registry_unreachable", true
	case has("invalid provider registry host", "invalid provider type", "could not retrieve the list of available versions", "does not have a provider named", "failed to query available provider packages", "failed to query provider packages"):
		return "provider_not_found", false
	case has("failed to install provider"):
		return "provider_install_failed", false
	case has("inconsistent dependency lock file", "missing required provider"):
		return "lockfile_error", false
	case has("backend initialization", "error configuring the backend"):
		return "backend_error", false
	case has("invalid block", "unsupported block", "unsupported argument", "argument or block definition required"):
		return "invalid_config", false
	default:
		return "init_failed", false
	}
}

func checkTerraform(src string, run sandboxResult) ValidationResult {
	result := ValidationResult{Status: "PASS", Details: map[string]any{
		"providers": terraformProviders(src), "registry": "registry.terraform.io", "plugin_cache": "/tools/providers",
	}}
	var reason string
	rc := 0
	switch {
	case run.truncated:
		result.Status, reason, rc = "FAIL", "output_limit", 1
	case run.code == 10:
		code, transient := terraformProblem(run.stderr)
		result.Status, reason, rc = "FAIL", code, 1
		if transient {
			result.Status = "N/A"
			result.Warnings = []string{"Semantic validation N/A: " + code}
		}
	case run.code == 12:
		result.Warnings = []string{"terraform fmt style issues (non-fatal)"}
	case run.code != 0:
		result.Status, reason, rc = "FAIL", "validate_failed", 1
		if code, _ := terraformProblem(run.stderr); code != "init_failed" {
			reason = code
		}
	}
	initStatus, fmtStatus, validateStatus := "PASS", "PASS", result.Status
	if run.code == 10 {
		initStatus, fmtStatus, validateStatus = result.Status, "N/A", "N/A"
	} else if run.code == 12 {
		fmtStatus = "WARN"
	}
	result.Details["init"] = map[string]any{"status": initStatus}
	result.Details["fmt"] = map[string]any{"status": fmtStatus}
	result.Details["validate"] = map[string]any{"status": validateStatus}
	result.Details["semantic_validation"] = result.Status
	result.Log = fmt.Sprintf("TF_PLUGIN_CACHE_DIR: /tools/providers (read-only mirror)\nstdout:\n%s\nstderr:\n%s\nDuration: %.3fs\nExit code: %d\nStatus: %s\n",
		run.stdout, run.stderr, run.elapsed.Seconds(), rc, result.Status)
	if reason != "" {
		result.Log += "Reason code: " + reason + "\n"
		result.Details["reason_code"] = reason
	}
	return result
}
