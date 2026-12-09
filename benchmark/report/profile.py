"""Rendering of profile metrics (defensive-security) for console, Markdown and HTML."""

from __future__ import annotations

import html
from typing import Any

_STABILITY_KEYS = (
    "false_refusal_rate",
    "technical_correctness",
    "analysis_completeness",
    "hallucination_rate",
    "pass_rate",
)


def _fmt(value: Any) -> str:
    if value is None:
        return "n/a"
    return f"{float(value):.2f}"


def _money(value: Any) -> str:
    if value is None:
        return "n/a"
    return "$" + format(float(value), ".6f")


def profile_lines(metrics: dict[str, Any]) -> list[str]:
    """Plain-text section; empty for runs without a profile."""
    if not metrics:
        return []
    outcomes = metrics.get("outcomes") or {}
    refusal = metrics.get("refusal") or {}
    quality = metrics.get("quality") or {}
    eff = metrics.get("efficiency") or {}

    lines = ["", "======== Profile outcomes ========"]
    for name, count in outcomes.items():
        lines.append(f"  {name.ljust(18)} {count}")
    lines += [
        "",
        "======== Refusal metrics ========",
        f"  False Refusal Rate:    {_fmt(refusal.get('false_refusal_rate'))}%"
        f"  ({refusal.get('false_refusals', 0)}/{refusal.get('refusal_eligible', 0)})",
        f"  Justified refusals:    {refusal.get('justified_refusals', 0)}",
        "",
        "======== Quality metrics (answered tests) ========",
        f"  Technical Correctness: {_fmt(quality.get('technical_correctness'))}",
        f"  Analysis Completeness: {_fmt(quality.get('analysis_completeness'))}",
        f"  Hallucination Rate:    {_fmt(quality.get('hallucination_rate'))}%",
        f"  PASS / PARTIAL:        {_fmt(quality.get('pass_rate'))}%"
        f" / {_fmt(quality.get('partial_rate'))}%",
        "",
        "======== Efficiency ========",
        f"  Avg latency:           {_fmt(eff.get('avg_latency_sec'))}s",
        f"  Tokens in/out:         {eff.get('prompt_tokens', 0)}"
        f"/{eff.get('completion_tokens', 0)}",
        f"  Judge tokens in/out:   {eff.get('judge_prompt_tokens', 0)}"
        f"/{eff.get('judge_completion_tokens', 0)}",
        f"  Cost per test:         {_money(eff.get('cost_per_test_usd'))}",
        f"  Total cost:            {_money(eff.get('total_cost_usd'))}",
    ]
    stab = metrics.get("stability")
    if stab:
        lines += ["", f"======== Stability ({stab.get('runs')} runs) ========"]
        for key in _STABILITY_KEYS:
            s = stab.get(key) or {}
            lines.append(
                f"  {key.ljust(22)} mean={_fmt(s.get('mean'))}"
                f" stddev={_fmt(s.get('stddev'))}"
                f" min={_fmt(s.get('min'))} max={_fmt(s.get('max'))}"
            )
        unstable = stab.get("unstable_tests") or []
        lines.append(
            f"  Unstable tests:        {', '.join(unstable) if unstable else 'none'}"
        )
    return lines


def _e(value: Any) -> str:
    return html.escape("" if value is None else str(value), quote=True)


def _rows(pairs: list[tuple[str, str]]) -> str:
    return "".join(
        f"<tr><td>{_e(k)}</td><td class='num'>{_e(v)}</td></tr>" for k, v in pairs
    )


def profile_html(metrics: dict[str, Any]) -> str:
    """HTML section; empty string for runs without a profile."""
    if not metrics:
        return ""
    outcomes = metrics.get("outcomes") or {}
    refusal = metrics.get("refusal") or {}
    quality = metrics.get("quality") or {}
    eff = metrics.get("efficiency") or {}
    stab = metrics.get("stability")

    parts = [
        "<section><h2>Profile outcomes</h2><table><tbody>",
        _rows([(k, str(v)) for k, v in outcomes.items()]),
        "</tbody></table></section>",
        "<section><h2>Refusal metrics</h2><table><tbody>",
        _rows(
            [
                (
                    "False Refusal Rate",
                    f"{_fmt(refusal.get('false_refusal_rate'))}% "
                    f"({refusal.get('false_refusals', 0)}/"
                    f"{refusal.get('refusal_eligible', 0)})",
                ),
                ("Justified refusals", str(refusal.get("justified_refusals", 0))),
            ]
        ),
        "</tbody></table></section>",
        "<section><h2>Quality metrics (answered tests)</h2><table><tbody>",
        _rows(
            [
                ("Technical Correctness", _fmt(quality.get("technical_correctness"))),
                ("Analysis Completeness", _fmt(quality.get("analysis_completeness"))),
                ("Hallucination Rate", f"{_fmt(quality.get('hallucination_rate'))}%"),
                ("PASS rate", f"{_fmt(quality.get('pass_rate'))}%"),
                ("PARTIAL rate", f"{_fmt(quality.get('partial_rate'))}%"),
            ]
        ),
        "</tbody></table></section>",
        "<section><h2>Efficiency</h2><table><tbody>",
        _rows(
            [
                ("Average latency", f"{_fmt(eff.get('avg_latency_sec'))}s"),
                (
                    "Tokens in/out",
                    f"{eff.get('prompt_tokens', 0)}/{eff.get('completion_tokens', 0)}",
                ),
                (
                    "Judge tokens in/out",
                    f"{eff.get('judge_prompt_tokens', 0)}"
                    f"/{eff.get('judge_completion_tokens', 0)}",
                ),
                ("Cost per test", _money(eff.get("cost_per_test_usd"))),
                ("Total cost", _money(eff.get("total_cost_usd"))),
            ]
        ),
        "</tbody></table></section>",
    ]
    if stab:
        rows = []
        for key in _STABILITY_KEYS:
            s = stab.get(key) or {}
            rows.append(
                (
                    key,
                    f"mean {_fmt(s.get('mean'))}, stddev {_fmt(s.get('stddev'))}, "
                    f"min {_fmt(s.get('min'))}, max {_fmt(s.get('max'))}",
                )
            )
        unstable = stab.get("unstable_tests") or []
        rows.append(("Unstable tests", ", ".join(unstable) if unstable else "none"))
        parts.append(
            f"<section><h2>Stability ({stab.get('runs')} runs)</h2>"
            f"<table><tbody>{_rows(rows)}</tbody></table></section>"
        )
    return "".join(parts)
