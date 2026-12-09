"""HTML report writer: rich per-model report alongside report.md."""

from __future__ import annotations

import html
from pathlib import Path

from benchmark.core.models import BenchmarkResult, TestResult
from benchmark.core.scoring import (
    ARTIFACT_VALIDATORS,
    is_knowledge_test,
    performance_stats,
)


def _e(value: object) -> str:
    return html.escape("" if value is None else str(value), quote=True)


def _fmt_score(v: float | None) -> str:
    if v is None:
        return "n/a"
    return f"{v:.2f}"


def _validation_status(t: TestResult) -> str:
    if t.validator == "go":
        return t.compile
    if t.validator in ARTIFACT_VALIDATORS:
        return t.validate
    return "N/A"


def _badge(status: str) -> str:
    key = (status or "N/A").upper()
    cls = {
        "PASS": "ok",
        "FAIL": "bad",
        "N/A": "na",
    }.get(key, "na")
    return f'<span class="badge {cls}">{_e(key)}</span>'


def _score_bar(score: float | None, *, max_v: float = 100.0) -> str:
    if score is None:
        return '<div class="bar"><span style="width:0%"></span></div>'
    pct = max(0.0, min(100.0, 100.0 * float(score) / max_v))
    return (
        f'<div class="bar" title="{_e(_fmt_score(score))}">'
        f'<span style="width:{pct:.1f}%"></span></div>'
    )


def _pre(text: str) -> str:
    return f"<pre><code>{_e(text)}</code></pre>"


def _test_row(t: TestResult) -> str:
    know = f"{t.judge.score}/10" if t.judge else "N/A"
    tps = f"{t.tokens_per_sec:.2f}" if t.tokens_per_sec is not None else "—"
    return (
        "<tr>"
        f'<td><a href="#test-{_e(t.name)}">{_e(t.name)}</a></td>'
        f"<td>{_e(t.category)}</td>"
        f"<td>{_badge(t.result)}</td>"
        f"<td>{_badge(_validation_status(t))}</td>"
        f"<td>{_e(know)}</td>"
        f'<td class="num">{t.duration_sec:.2f}s</td>'
        f'<td class="num">{_e(tps)}</td>'
        "</tr>"
    )


def _test_detail(t: TestResult) -> str:
    parts: list[str] = []
    parts.append(f'<section class="test" id="test-{_e(t.name)}">')
    parts.append(
        f"<h3>{_e(t.name)} {_badge(t.result)} "
        f'<span class="meta">{_e(t.category)} · {_e(t.validator)}</span></h3>'
    )
    tps = f"{t.tokens_per_sec:.2f}" if t.tokens_per_sec is not None else "n/a"
    know = f"{t.judge.score}/10" if t.judge else "N/A"
    parts.append("<ul class='kv'>")
    parts.append(f"<li><b>Validation</b> {_badge(_validation_status(t))}</li>")
    parts.append(f"<li><b>Knowledge</b> {_e(know)}</li>")
    parts.append(f"<li><b>Duration</b> {t.duration_sec:.2f}s</li>")
    parts.append(f"<li><b>Tokens/sec</b> {_e(tps)}</li>")
    parts.append(f"<li><b>Exit</b> {t.exit_code}</li>")
    parts.append("</ul>")

    parts.append("<details open><summary>Prompt</summary>")
    parts.append(_pre(t.prompt))
    parts.append("</details>")

    parts.append("<details><summary>Full model response</summary>")
    parts.append(_pre(t.response))
    parts.append("</details>")

    if t.validation_log:
        parts.append("<details><summary>Validation log</summary>")
        parts.append(_pre(t.validation_log))
        parts.append("</details>")

    if t.judge is not None:
        parts.append("<details open><summary>Judge</summary>")
        parts.append("<ul class='kv'>")
        parts.append(f"<li><b>Score</b> {t.judge.score}/10</li>")
        parts.append(
            f"<li><b>Hallucination</b> "
            f"{'yes' if t.judge.hallucination else 'no'}</li>"
        )
        parts.append(f"<li><b>Reason</b> {_e(t.judge.reason)}</li>")
        parts.append("</ul>")
        if t.judge.issues:
            parts.append("<ul>")
            for issue in t.judge.issues:
                parts.append(f"<li>{_e(issue)}</li>")
            parts.append("</ul>")
        parts.append("</details>")

    if t.warnings:
        parts.append("<details open><summary>Warnings</summary><ul>")
        for w in t.warnings:
            parts.append(f"<li>{_e(w)}</li>")
        parts.append("</ul></details>")

    parts.append("</section>")
    return "\n".join(parts)


def render_report_html(result: BenchmarkResult) -> str:
    rated = result.tests
    stats = performance_stats(rated) or {}
    knowledge = [t for t in rated if is_knowledge_test(t)]

    compile_rows = ""
    if result.compile_rate:
        for name, entry in sorted(result.compile_rate.items()):
            compile_rows += (
                f"<tr><td>{_e(name)}</td>"
                f"<td class='num'>{_e(entry.as_fraction())}</td></tr>"
            )
    else:
        compile_rows = "<tr><td colspan='2'>No artifact tests</td></tr>"

    know_rows = ""
    if knowledge:
        for t in knowledge:
            score = str(t.judge.score) if t.judge else "n/a"
            know_rows += (
                f"<tr><td>{_e(t.name)}</td>" f"<td class='num'>{_e(score)}</td></tr>"
            )
    else:
        know_rows = "<tr><td colspan='2'>No knowledge tests</td></tr>"

    test_rows = "".join(_test_row(t) for t in rated)
    details = "\n".join(_test_detail(t) for t in rated)

    avg_tps = stats.get("avg_tokens_per_sec")
    avg_tps_s = f"{avg_tps:.2f}" if isinstance(avg_tps, (int, float)) else "n/a"
    slow = stats.get("slowest") or {}
    fast = stats.get("fastest") or {}

    notes = ""
    if result.notes:
        notes = (
            "<section><h2>Notes</h2><ul>"
            + "".join(f"<li>{_e(n)}</li>" for n in result.notes)
            + "</ul></section>"
        )

    from benchmark.report.profile import profile_html

    profile_section = profile_html(result.profile_metrics)

    return f"""<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width, initial-scale=1"/>
<title>LLM Bench — {_e(result.model)}</title>
<style>
:root {{
  --bg: #f6f3ee;
  --panel: #fffdf9;
  --ink: #1c1a17;
  --muted: #5c574f;
  --line: #d9d2c5;
  --ok: #1f7a4c;
  --ok-bg: #dcefdf;
  --bad: #a12828;
  --bad-bg: #f6d7d4;
  --na: #6b655c;
  --na-bg: #ebe6dc;
  --accent: #0b5f7a;
  --bar: #c9e4ec;
  --bar-fill: #0b5f7a;
}}
* {{ box-sizing: border-box; }}
body {{
  margin: 0;
  color: var(--ink);
  background:
    radial-gradient(1200px 500px at 10% -10%, #e7f3f6 0%, transparent 55%),
    linear-gradient(180deg, #efe9df, var(--bg));
  font: 16px/1.5 "IBM Plex Sans", "Segoe UI", sans-serif;
}}
main {{
  max-width: 1100px;
  margin: 0 auto;
  padding: 2rem 1.25rem 4rem;
}}
h1,h2,h3 {{ font-family: "IBM Plex Serif", Georgia, serif; font-weight: 600; }}
h1 {{ font-size: 1.9rem; margin: 0 0 .35rem; }}
h2 {{ font-size: 1.25rem; margin: 2rem 0 .75rem; border-bottom: 1px solid var(--line); padding-bottom: .35rem; }}
h3 {{ font-size: 1.05rem; margin: 0 0 .6rem; }}
.sub {{ color: var(--muted); margin-bottom: 1.25rem; }}
.cards {{
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: .75rem;
  margin: 1rem 0 1.5rem;
}}
.card {{
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: .9rem 1rem;
}}
.card .label {{ color: var(--muted); font-size: .8rem; text-transform: uppercase; letter-spacing: .04em; }}
.card .value {{ font-size: 1.55rem; font-weight: 700; margin-top: .2rem; }}
.card .value.final {{ color: var(--accent); }}
.bar {{
  height: .45rem;
  background: var(--bar);
  border-radius: 999px;
  overflow: hidden;
  margin-top: .55rem;
}}
.bar > span {{
  display: block;
  height: 100%;
  background: var(--bar-fill);
}}
table {{
  width: 100%;
  border-collapse: collapse;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 10px;
  overflow: hidden;
}}
th, td {{
  padding: .55rem .7rem;
  border-bottom: 1px solid var(--line);
  text-align: left;
  vertical-align: top;
}}
th {{ background: #f0ebe2; font-size: .82rem; text-transform: uppercase; letter-spacing: .03em; color: var(--muted); }}
tr:last-child td {{ border-bottom: 0; }}
td.num, th.num {{ text-align: right; font-variant-numeric: tabular-nums; }}
.badge {{
  display: inline-block;
  padding: .1rem .45rem;
  border-radius: 999px;
  font-size: .78rem;
  font-weight: 700;
  letter-spacing: .02em;
}}
.badge.ok {{ color: var(--ok); background: var(--ok-bg); }}
.badge.bad {{ color: var(--bad); background: var(--bad-bg); }}
.badge.na {{ color: var(--na); background: var(--na-bg); }}
.grid2 {{
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 1rem;
}}
.panel {{
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 1rem;
}}
.test {{
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 1rem 1.1rem;
  margin: 1rem 0;
}}
.test .meta {{ color: var(--muted); font-weight: 400; font-size: .9rem; }}
.kv {{ list-style: none; padding: 0; margin: 0 0 .75rem; display: flex; flex-wrap: wrap; gap: .4rem .9rem; }}
.kv li {{ color: var(--muted); }}
.kv b {{ color: var(--ink); margin-right: .25rem; }}
details {{ margin: .55rem 0; }}
summary {{ cursor: pointer; font-weight: 600; color: var(--accent); }}
pre {{
  margin: .5rem 0 0;
  padding: .85rem;
  background: #171512;
  color: #f4efe6;
  border-radius: 8px;
  overflow: auto;
  font: 13px/1.45 "IBM Plex Mono", "Consolas", monospace;
  max-height: 28rem;
}}
a {{ color: var(--accent); text-decoration: none; }}
a:hover {{ text-decoration: underline; }}
footer {{ margin-top: 2rem; color: var(--muted); font-size: .9rem; }}
</style>
</head>
<body>
<main>
  <h1>LLM Bench Report</h1>
  <p class="sub">
    <b>{_e(result.model)}</b>
    · {_e(result.date)}
    · backend {_e(result.backend)}
    · v{_e(result.benchmark_version)}
    {f'· judge {_e(result.judge_model)}' if result.judge_model else ''}
    · scoring {_e(result.scoring_mode)}
    · comparable {'yes' if result.comparable else 'no'}
  </p>

  <div class="cards">
    <div class="card">
      <div class="label">Final</div>
      <div class="value final">{_e(_fmt_score(result.final_score))}</div>
      {_score_bar(result.final_score)}
    </div>
    <div class="card">
      <div class="label">Validation</div>
      <div class="value">{_e(_fmt_score(result.validation_score))}</div>
      {_score_bar(result.validation_score)}
    </div>
    <div class="card">
      <div class="label">Knowledge</div>
      <div class="value">{_e(_fmt_score(result.knowledge_score))}</div>
      {_score_bar(result.knowledge_score)}
    </div>
    <div class="card">
      <div class="label">Performance</div>
      <div class="value">{_e(_fmt_score(result.performance_score))}</div>
      {_score_bar(result.performance_score)}
    </div>
    <div class="card">
      <div class="label">Avg tok/s</div>
      <div class="value">{_e(avg_tps_s)}</div>
    </div>
  </div>

  <div class="grid2">
    <div class="panel">
      <h2>Validation</h2>
      <table>
        <thead><tr><th>Validator</th><th class="num">Passed</th></tr></thead>
        <tbody>{compile_rows}</tbody>
      </table>
    </div>
    <div class="panel">
      <h2>Knowledge</h2>
      <table>
        <thead><tr><th>Test</th><th class="num">Judge</th></tr></thead>
        <tbody>{know_rows}</tbody>
      </table>
    </div>
  </div>

  <h2>Performance</h2>
  <div class="panel">
    <ul class="kv">
      <li><b>Avg latency</b> {_e(stats.get('avg_latency_sec', 'n/a'))}s</li>
      <li><b>Avg tok/s</b> {_e(avg_tps_s)}</li>
      <li><b>Slowest</b> {_e(slow.get('name', 'n/a'))} ({_e(slow.get('duration_sec', 'n/a'))}s)</li>
      <li><b>Fastest</b> {_e(fast.get('name', 'n/a'))} ({_e(fast.get('duration_sec', 'n/a'))}s)</li>
      <li><b>Score</b> {_e(_fmt_score(result.performance_score))}</li>
    </ul>
  </div>

  <h2>Tests</h2>
  <table>
    <thead>
      <tr>
        <th>Test</th><th>Category</th><th>Overall</th><th>Validation</th>
        <th>Knowledge</th><th class="num">Time</th><th class="num">tok/s</th>
      </tr>
    </thead>
    <tbody>
      {test_rows}
    </tbody>
  </table>

  {profile_section}
  {notes}

  <h2>Test details</h2>
  {details}

  <footer>
    Generated by LLM Bench · also see <code>report.md</code> and <code>benchmark.json</code>
  </footer>
</main>
</body>
</html>
"""


def write_report_html(path: Path, result: BenchmarkResult) -> None:
    path.write_text(render_report_html(result), encoding="utf-8")
