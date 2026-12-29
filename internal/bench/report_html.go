package bench

import (
	"html/template"
	"strings"
)

// RenderHTML returns one offline document. Keep model output, validator logs
// and all judge-supplied text in html/template's escaped text contexts.
func RenderHTML(b BenchmarkResult) (string, error) {
	var out strings.Builder
	if err := reportHTML.Execute(&out, newReport(b)); err != nil {
		return "", err
	}
	return out.String(), nil
}

var reportHTML = template.Must(template.New("report").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>LLM Bench — {{.Model}}</title>
<style>
:root{--ink:#1b252b;--accent:#005b72;--dim:#55626b;--line:#dadbd6;--paper:#fffefa}
*{box-sizing:border-box}
body{margin:0;color:var(--ink);background:linear-gradient(172deg,#e4f2f1,transparent 26rem),#f6f4ef;font:16px/1.5 system-ui,sans-serif;font-variant-numeric:tabular-nums}
main{max-width:74rem;margin:auto;padding:2rem clamp(.9rem,3vw,2rem) 4rem;overflow-wrap:anywhere}
header{display:flex;justify-content:space-between;gap:1rem;align-items:baseline;flex-wrap:wrap;padding-bottom:.8rem;border-bottom:1px solid #aabdbe}
nav{display:flex;gap:1.25rem;flex-wrap:wrap}
.brand,nav,th,.label{font-size:.76rem;text-transform:uppercase;font-weight:650;letter-spacing:.07em}
.brand{color:var(--accent);font-size:.9rem}
a,summary{color:var(--accent);text-underline-offset:3px}
h1,h2,h3{font-family:Georgia,serif;line-height:1.25}
h1{font-size:clamp(1.8rem,5vw,2.8rem);margin:1.5rem 0 .5rem}
h2{margin:1.75rem 0 .85rem;font-size:1.4rem}
h3{font-size:1.1rem;margin:.3rem 0 1rem}
p{margin:.5rem 0 1rem;color:var(--dim)}
ul{padding-left:1.25rem}
.cards,.grid{display:grid;gap:.8rem;grid-template-columns:repeat(auto-fit,minmax(min(100%,11rem),1fr));margin:1.4rem 0}
.grid{grid-template-columns:repeat(auto-fit,minmax(min(100%,25rem),1fr))}
.panel,.card,.scroll{min-width:0;background:var(--paper);border:1px solid var(--line);border-radius:.65rem;padding:1rem}
.panel h2{margin:.2rem 0 1rem;font-size:1.25rem}
.card:first-child{background:#07566a;color:white;border-color:#07566a}
.card:first-child .label{color:#d1ebef}
.label,dt,th,footer,small{color:var(--dim)}
.card strong{display:block;font-size:1.6rem;margin:.2rem 0}
progress{display:block;width:100%;height:.42rem;accent-color:var(--accent)}
.card:first-child progress{accent-color:#a8e8d1}
.scroll{padding:0;overflow-x:auto}
table{border-collapse:collapse;width:100%;text-align:left}
td,th{padding:.67rem .85rem;vertical-align:top}
th{background:#ebece6}
tr+tr,tbody tr:first-child{border-top:1px solid var(--line)}
tbody tr:hover{background:#f2f7f6}
td.num,th.num{text-align:right;white-space:nowrap}
dl{margin:0}
dl>div{display:flex;justify-content:space-between;gap:1rem;padding:.4rem 0;border-bottom:1px solid var(--line)}
dl>div:last-child{border-bottom:0}
dd{margin:0;text-align:right}
dt,dd{min-width:0}
.badge{display:inline-block;font:650 .76rem/1.5 system-ui,sans-serif;background:#edece7;color:#555349;padding:.1rem .55rem;border-radius:.4rem}
[data-status=PASS]{background:#d8f1e5;color:#175f43}
[data-status=FAIL],[data-status=HALLUCINATION],[data-status=FALSE_REFUSAL],[data-status=TECHNICAL_FAILURE]{background:#fbe0db;color:#922e25}
[data-status=INFRA_ERROR],[data-status=PARTIAL]{background:#faedcc;color:#7e4e08}
.test{margin:1rem 0;scroll-margin:1rem}
.test:target{outline:2px solid var(--accent)}
.test h3 a{float:right;font:400 .85rem system-ui,sans-serif}
details{margin:.7rem 0}
summary{font-weight:600;cursor:pointer}
pre{white-space:pre-wrap;overflow:auto;max-height:32rem;padding:1rem;border-radius:.5rem;background:#18242a;color:#eef7fc;font:14px/1.5 ui-monospace,monospace;tab-size:4}
footer{font-size:.9rem;margin-top:2rem}
@media print{body{background:white}pre{max-height:none;background:white;color:black}.test{break-before:page}}
</style>
</head>
<body>
<main>
<header><div class="brand">LLM Bench Report</div>
<nav><a href="#metrics">Metrics</a><a href="#tests">Tests</a><a href="#details">Details</a></nav></header>
<h1>{{.Model}}</h1>
<p>{{.Date}} · {{.Backend}} · v{{.BenchmarkVersion}}{{if .JudgeModel}} · Judge {{.JudgeModel}}{{end}}
 · {{if .Profile}}{{.Profile}}{{else}}{{.ScoringMode}}{{end}} · Comparable {{if .Comparable}}yes{{else}}no{{end}}</p>

<div class="cards">{{range .Cards}}
<div class="card"><span class="label">{{.Label}}</span><strong>{{.Value}}</strong>
{{if and (not $.Profile) (ne .Value "n/a") (ne .Label "Avg tok/s")}}<progress aria-label="{{.Label}}" value="{{.Value}}" max="100"></progress>{{end}}</div>
{{end}}</div>

<details class="panel"><summary>Run configuration</summary>{{template "rows" .Summary}}</details>
{{if .Notes}}<section><h2>Notes</h2><ul>{{range .Notes}}<li>{{.}}</li>{{end}}</ul></section>{{end}}
{{if .ProfileSections}}<h2 id="metrics">Profile metrics</h2>
{{if index .ProfileMetrics "stability"}}<p>Outcome counts and per-test details describe the first repeat. Stability and evaluation counts cover all repeats.</p>{{end}}
<div class="grid">{{range .ProfileSections}}<section class="panel"><h3>{{.Title}}</h3>{{template "rows" .Rows}}</section>{{end}}</div>
{{else}}
<div id="metrics" class="grid">
<section class="panel"><h2>Validation</h2><p>Passed / tested by validator</p>
{{if .Validation}}{{template "rows" .Validation}}{{else}}No artifact tests{{end}}
{{if .Coverage}}<small>Coverage · {{.Coverage}}</small>{{end}}</section>
<section class="panel"><h2>Knowledge</h2><p>Judge scores for text tasks</p>
{{if .Knowledge}}{{template "rows" .Knowledge}}{{else}}No knowledge tests{{end}}</section>
</div>
{{end}}
<section class="panel"><h2>Performance</h2>
{{if .Performance}}{{template "rows" .Performance}}{{else}}No timing data{{end}}</section>

<h2 id="tests">Tests</h2>
<div class="scroll"><table>
<thead><tr><th>Test</th><th>Category</th><th>Overall</th><th>Validation</th><th>Knowledge</th><th class="num">Time</th><th class="num">tok/s</th></tr></thead>
<tbody>{{range $i,$t:=.TestRows}}
<tr><td><a href="#test-{{$i}}">{{.Name}}</a></td><td>{{.Category}}</td>
<td>{{template "badge" .Overall}}</td><td>{{template "badge" .Status}}</td><td>{{.Knowledge}}</td><td class="num">{{.Time}}</td><td class="num">{{.Speed}}</td></tr>
{{end}}</tbody></table></div>

<h2 id="details">Test details</h2>
{{range $i,$t:=.TestRows}}
<section id="test-{{$i}}" class="panel test">
<h3><a href="#tests">Back to tests ↑</a>{{.Name}} {{template "badge" .Overall}}</h3>
<p>{{.Category}} · Validator {{.Validator}} · Validation {{template "badge" .Status}} · Knowledge {{.Knowledge}} · Duration {{.Time}} · Tokens/sec {{.Speed}} · Exit {{.ExitCode}}</p>
<details open><summary>Prompt</summary><pre><code>{{.Prompt}}</code></pre></details>
<details><summary>Full model response</summary><pre><code>{{.Response}}</code></pre></details>
{{if .Language}}<details><summary>Extracted code blocks</summary>{{range .Blocks}}<pre><code>{{.}}</code></pre>{{else}}No matching code blocks extracted{{end}}</details>{{end}}
{{with .Stages}}<details><summary>Validation stages and reference checks</summary><pre><code>{{.}}</code></pre></details>{{end}}
{{with .ValidationLog}}<details><summary>Validation log</summary><pre><code>{{.}}</code></pre></details>{{end}}
{{with .JudgeRows}}<details open><summary>Judge</summary>{{template "rows" .}}</details>{{end}}
{{if .Warnings}}<details open><summary>Warnings</summary><ul>{{range .Warnings}}<li>{{.}}</li>{{end}}</ul></details>{{end}}
</section>
{{end}}
<footer>Generated by LLM Bench · also see <code>report.md</code> and <code>benchmark.json</code></footer>
</main>
</body>
</html>
{{define "badge"}}<span class="badge" data-status="{{.}}">{{.}}</span>{{end}}
{{define "rows"}}<dl>{{range .}}<div><dt>{{.Label}}</dt><dd>{{.Value}}</dd></div>{{end}}</dl>{{end}}`))
