package docs_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Use the browser already present on the GitHub runner. Keep the archived
// rows visible at phone widths and independent of the current study's filters.
func TestResultsPage(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			t.Fatal(err)
		}
		t.Skip("Google Chrome is not installed")
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir("../examples")))
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!doctype html><iframe src="/" height="4000"></iframe><output>Loading</output>
<script>
const frame = document.querySelector('iframe');
const result = document.querySelector('output');
frame.onload = async () => {
  try {
    const doc = frame.contentDocument;
    const get = id => doc.getElementById(id);
    const models = (await (await fetch(get('snapshot').href)).json()).models;
    while (get('dashboard').hidden) await new Promise(resolve => setTimeout(resolve, 20));
    for (const width of [320, 390, 768, 1360]) {
      frame.width = width;
      if (frame.clientWidth !== width || doc.documentElement.scrollWidth > width) throw Error('Overflow at ' + width);
      const rows = doc.querySelectorAll('table[aria-labelledby="earlier"] tbody tr');
      if (rows.length !== 5 || [...rows].some(row => !row.offsetWidth)) throw Error('Missing archived rows');
    }
    const names = () => [...get('rows').rows].map(row => row.cells[0].textContent.replace(/ †$/, ''));
    const check = expected => {
      if (JSON.stringify(names()) !== JSON.stringify(expected.map(m => m.name))) throw Error('Wrong rows ' + names());
    };
    get('sort').value = 'name';
    get('sort').onchange();
    models.sort((a,b) => a.name.localeCompare(b.name));
    check(models);
    get('filter').click();
    check(models.filter(m => m.comparable));
    get('detail').value = 'profile';
    get('detail').onchange();
    check(models.filter(m => m.security.comparable));
    if (doc.querySelectorAll('table[aria-labelledby="earlier"] tbody tr').length !== 5) throw Error('Filtered archive');
    result.textContent = 'Passed';
  } catch (err) { result.textContent = err.message; }
};
</script>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-background-networking",
		"--user-data-dir="+t.TempDir(), "--virtual-time-budget=5000", "--dump-dom", server.URL+"/check").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "<output>Passed</output>") {
		t.Fatalf("browser check (%v): %s", err, out)
	}
}
