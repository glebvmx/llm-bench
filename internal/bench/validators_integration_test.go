package bench

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// Run against real, offline validators in CI. Build no models, and use
// no model credentials. Validate each artifact through the public path.
func TestSandboxIntegration(t *testing.T) {
	if os.Getenv("LLM_BENCH_SANDBOX_TEST") != "1" {
		t.Skip("run sandbox/prepare.sh and set LLM_BENCH_SANDBOX_TEST=1")
	}
	ctx := context.Background()
	if err := CheckTools(ctx, []TestCase{{Validator: "go"}, {Validator: "kubernetes"}, {Validator: "terraform"}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LLM_BENCH_API_KEY", "sandbox-sentinel")
	t.Setenv("LLM_BENCH_JUDGE_API_KEY", "sandbox-sentinel")
	const isolation = `package main
import ("os"; "fmt")
func main(){
    for _, key:=range []string{"LLM_BENCH_API_KEY","LLM_BENCH_JUDGE_API_KEY","TEAMOROUTER_API_KEY"}{
        if os.Getenv(key)!="" {panic("inherited key")}
    }
    if os.Getuid()==0 {panic("privileged user")}
    if _,err:=os.Stat("/var/run/docker.sock");!os.IsNotExist(err){panic("unexpected socket")}
    if _,err:=os.Stat("/sys/class/net/eth0");!os.IsNotExist(err){panic("unexpected network interface")}
    fmt.Println("ok")
}`
	const sortSrc = `package main
import ("fmt";"sort")
func main(){
    data:=[]int{5,2,9,1,5,6}
    sort.Ints(data)
    fmt.Println(data)
}`
	const nullSrc = `terraform {
  required_providers {
    null = { source = "hashicorp/null" }
  }
}
resource "null_resource" "x" {
  triggers = { a = "b" }
}
`
	const awsSrc = `terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 5.0" }
  }
}
provider "aws" { region = "us-east-1" }
resource "aws_vpc" "x" {
  cidr_block = "10.0.0.0/16"
}
`
	for _, tc := range []struct{ name, kind, src, status, log string }{
		{"isolation", "go", "^^^go\n" + isolation + "\n^^^\n^^^bash\nexit 1\n^^^", "PASS", "go run: PASS"},
		{"bad source", "go", "package main\nfunc main( {", "FAIL", "build_failed"},
		{"panic", "go", "package main\nfunc main() {panic(1)}", "FAIL", "runtime_failed"},
		{"good sort", "go", sortSrc, "PASS", "output check: PASS"},
		{"bad sort", "go", strings.Replace(sortSrc, "fmt.Println(data)", "fmt.Println(data[1:])", 1), "FAIL", "wrong_output"},
		{"timeout", "go", "package main\nimport \"time\"\nfunc main(){time.Sleep(time.Minute)}", "FAIL", "reason: timeout"},
		{"valid deployment", "kubernetes", validatorDeployment, "PASS", "kubeconform: PASS"},
		{"unknown kind", "kubernetes", "apiVersion: v1\nkind: FooBarBaz\nmetadata: {name: x}", "FAIL", "kubeconform: FAIL"},
		{"second block invalid", "kubernetes", "^^^yaml\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: x}\n^^^\n^^^yaml\n# comment\n^^^", "FAIL", "local schema: FAIL"},
		{"null provider", "terraform", nullSrc, "PASS", "### Validate"},
		{"provider cache", "terraform", nullSrc, "PASS", "### Init"},
		{"style warning", "terraform", strings.Replace(nullSrc, "  triggers", "triggers", 1), "PASS", "Status: WARN"},
		{"unavailable provider", "terraform", strings.Replace(nullSrc, "hashicorp/null", "hashicorp/unknown", 1), "FAIL", "Reason code:"},
		{"unknown argument", "terraform", strings.Replace(nullSrc, "triggers", "invented", 1), "FAIL", "### Validate"},
		{"valid aws", "terraform", awsSrc, "PASS", "### Validate"},
		{"invalid aws", "terraform", strings.Replace(awsSrc, "aws_vpc", "aws_not_real", 1), "FAIL", "### Validate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Validate(ctx, tc.kind, strings.ReplaceAll(tc.src, "^^^", "\x60\x60\x60"))
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != tc.status || !strings.Contains(r.Log, tc.log) {
				t.Fatalf("expected %s and %q, got %s\n%s", tc.status, tc.log, r.Status, r.Log)
			}
			if tc.kind == "terraform" {
				if r.Details["semantic_validation"] != tc.status {
					t.Fatal(r.Details)
				}
				for _, field := range []string{"Duration:", "Exit code:", "stdout:", "stderr:", "### Init", "TF_PLUGIN_CACHE_DIR:"} {
					if !strings.Contains(r.Log, field) {
						t.Errorf("missing %s", field)
					}
				}
			}
		})
	}
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := runSandbox(ctx, "go", "sleep 60", ""); err == nil || ctx.Err() == nil {
			t.Errorf("expected deadline, got %v", err)
		}
	})
}
