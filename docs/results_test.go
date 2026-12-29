package docs_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The public snapshot drives Pages. Verify the two tables GitHub renders
// from Markdown against it without reading any private run directories.
func TestPublishedResults(t *testing.T) {
	const snapshot = "measurements/2026-12-29.json"
	readme := read(t, "../README.md")
	page := read(t, "../examples/index.html")
	if !strings.Contains(page, `href="`+snapshot+`"`) || !strings.Contains(readme, "(examples/"+snapshot+")") {
		t.Fatal("README and Pages must link to the same measurements")
	}
	type counts struct{ Go, Kubernetes, Terraform, Written int }
	type series struct {
		Passed, HigherLimitTasks int
		Comparable               bool
	}
	var data struct {
		Date, Judge, SuiteSHA256, ProfileSHA256 string
		Categories                              counts
		SecurityTotal                           int
		Models                                  []struct {
			series
			Name     string
			Score    float64
			Checks   counts
			Security struct {
				series
				Hallucinations int
			}
		}
	}
	if err := json.Unmarshal([]byte(read(t, "../examples/"+snapshot)), &data); err != nil {
		t.Fatal(err)
	}
	date, err := time.Parse(time.DateOnly, data.Date)
	if err != nil || !strings.Contains(readme, date.Format("2 January 2006")) {
		t.Fatal("measurement date differs from README")
	}
	for file, hash := range map[string]string{
		"../tests.json": data.SuiteSHA256,
		"../datasets/defensive-security/1.0.0/tests.json": data.ProfileSHA256,
	} {
		if fmt.Sprintf("%x", sha256.Sum256([]byte(read(t, file)))) != hash {
			t.Fatalf("%s changed since the published run, check the provenance before updating the tables", file)
		}
	}
	total := data.Categories
	n := total.Go + total.Kubernetes + total.Terraform + total.Written
	if n != 70 || data.SecurityTotal != 14 || len(data.Models) != 4 || data.Judge != "claude-opus-5-6" {
		t.Fatal("unexpected suite, model count or judge for the December comparison")
	}
	tasks := fmt.Sprintf("| **Tasks** | **%d** | **%d** | **%d** | **%d** |", total.Go, total.Kubernetes, total.Terraform, total.Written)
	if !strings.Contains(readme, tasks) {
		t.Errorf("expected README totals %q", tasks)
	}
	mark := func(s series) string {
		if s.Comparable != (s.HigherLimitTasks == 0) {
			t.Fatal("inconsistent token limit and comparability in published run")
		}
		if s.Comparable {
			return ""
		}
		return "†"
	}
	for _, m := range data.Models {
		c := m.Checks
		if c.Go+c.Kubernetes+c.Terraform+c.Written != m.Passed || m.Security.Passed+m.Security.Hallucinations != data.SecurityTotal {
			t.Errorf("inconsistent totals for %s", m.Name)
		}
		summary := fmt.Sprintf("| %s | %.2f%s | %d/%d | %d/%d%s |", m.Name, m.Score, mark(m.series), m.Passed, n,
			m.Security.Passed, data.SecurityTotal, mark(m.Security.series))
		checks := fmt.Sprintf("| %s | %d | %d | %d | %d |", m.Name, c.Go, c.Kubernetes, c.Terraform, c.Written)
		for _, row := range []string{summary, checks} {
			if strings.Count(readme, row) != 1 {
				t.Errorf("expected one README row %q", row)
			}
		}
	}
}
