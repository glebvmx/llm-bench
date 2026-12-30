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
	files := http.FileServer(http.Dir("../examples"))
	mux.Handle("/", files)
	// Exercise the same page with the mixed-limit snapshot. Main and security
	// filters must exclude different rows even when today's data has no gaps.
	mux.Handle("/previous/", http.StripPrefix("/previous", files))
	mux.HandleFunc("/previous/measurements/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../examples/measurements/2026-12-29.json")
	})
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!doctype html><iframe src="/" height="4000"></iframe><output>Loading</output>
<script>
const frame = document.querySelector('iframe');
const result = document.querySelector('output');
frame.onload = async () => {
  try {
    const doc = frame.contentDocument;
    const get = id => doc.getElementById(id);
    const {models, date, defaultLimit} = await (await fetch(get('snapshot').href)).json();
    const previous = frame.getAttribute('src') === '/previous/';
    if (previous && date !== '2026-12-29') throw Error('Missing mixed-limit snapshot');
    while (get('dashboard').hidden) await new Promise(resolve => setTimeout(resolve, 20));
    const archive = doc.querySelector('table[aria-labelledby="earlier"]');
    const names = () => [...get('rows').rows].map(row => row.cells[0].textContent.replace(/ †$/, ''));
    const check = expected => {
      if (JSON.stringify(names()) !== JSON.stringify(expected.map(m => m.name))) throw Error('Wrong rows ' + names());
      const rows = archive.tBodies[0].rows;
      if (rows.length !== 5 || [...rows].some(row => !row.offsetWidth)) throw Error('Missing archived rows');
      if (frame.clientWidth < 700) {
        for (const panel of doc.querySelectorAll('.panel.scroll')) {
          if (panel.scrollWidth > panel.clientWidth) throw Error('Table overflow at ' + frame.width);
        }
      }
    };
    const select = (id, value) => {
      get(id).value = value;
      get(id).dispatchEvent(new Event('change'));
    };
    models.sort((a,b) => a.name.localeCompare(b.name));
    for (const width of [320, 390, 768, 1360]) {
      frame.width = width;
      if (frame.clientWidth !== width || doc.documentElement.scrollWidth > width) throw Error('Overflow at ' + width);
      select('detail', 'scores');
      select('sort', 'name');
      check(models);
      if (get('filter').closest('label').hidden !== models.every(m => m.comparable))
        throw Error('Wrong main filter visibility');
      get('filter').click();
      check(models.filter(m => m.comparable));
      select('detail', 'profile');
      if (get('filter').closest('label').hidden !== models.every(m => m.security.comparable))
        throw Error('Wrong security filter visibility');
      check(models.filter(m => m.security.comparable));
      get('filter').click();
      check(models);
      select('detail', 'speed');
      check(models);
      for (const [i, model] of models.entries()) {
        const limit = model.higherLimitTasks ? 'Mixed' : (model.maxTokens ?? defaultLimit).toLocaleString('en-US');
        if (get('rows').rows[i].cells[3].textContent !== limit)
          throw Error('Wrong output limit for ' + model.name);
      }
      select('sort', 'best');
    }
    if (previous) result.textContent = 'Passed';
    else frame.src = '/previous/';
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
