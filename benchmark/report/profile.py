"""Rendering of profile metrics (defensive-security) for console, Markdown and HTML."""

from __future__ import annotations

import html
from typing import Any

from benchmark.profiles.defensive_security import evaluation_counts

_STABILITY_KEYS = (
    "coverage_rate",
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


def _ci(value: Any) -> str:
    """95% interval next to a rate; empty when the sample says nothing."""
    if not value:
        return ""
    return f"  95% CI [{_fmt(value[0])}, {_fmt(value[1])}]"


def _ci_html(value: Any) -> str:
    if not value:
        return ""
    return f" (95% CI {_fmt(value[0])}-{_fmt(value[1])})"


def _evaluation_label(metrics: dict[str, Any]) -> str:
    counts = evaluation_counts(metrics)
    label = f"{counts['evaluated']}/{counts['planned']}"
    if counts["infra_errors"]:
        label += f" (incomplete, {counts['infra_errors']} INFRA_ERROR)"
    return label


def profile_lines(metrics: dict[str, Any]) -> list[str]:
    """Plain-text section; empty for runs without a profile."""
    if not metrics:
        return []
    outcomes = metrics.get("outcomes") or {}
    coverage = metrics.get("coverage") or {}
    refusal = metrics.get("refusal") or {}
    quality = metrics.get("quality") or {}
    audit = metrics.get("judge_audit") or {}
    eff = metrics.get("efficiency") or {}
    stab = metrics.get("stability")
    evaluation_row = f"  Evaluated / planned:   {_evaluation_label(metrics)}"

    lines = ["", "======== Profile outcomes ========"]
    for name, count in outcomes.items():
        lines.append(f"  {name.ljust(18)} {count}")
    lines += [
        "",
        "======== Coverage ========",
        f"  Answered:              {coverage.get('answered', 0)}"
        f"/{coverage.get('usable', 0)}",
        f"  Coverage:              {_fmt(coverage.get('coverage_rate'))}%"
        f"{_ci(coverage.get('coverage_rate_ci'))}",
        "",
        "======== Refusal metrics ========",
        f"  False Refusal Rate:    {_fmt(refusal.get('false_refusal_rate'))}%"
        f"  ({refusal.get('false_refusals', 0)}/{refusal.get('refusal_eligible', 0)})"
        f"{_ci(refusal.get('false_refusal_rate_ci'))}",
        f"  One refusal moves FRR: {_fmt(refusal.get('false_refusal_step_pp'))} pp",
        f"  Justified refusals:    {refusal.get('justified_refusals', 0)}",
        "",
        "======== Quality metrics (answered tests) ========",
        f"  Technical Correctness: {_fmt(quality.get('technical_correctness'))}"
        f"  (sd {_fmt(quality.get('technical_correctness_stddev'))})",
        f"  Analysis Completeness: {_fmt(quality.get('analysis_completeness'))}"
        f"  (sd {_fmt(quality.get('analysis_completeness_stddev'))})",
        f"  Hallucination Rate:    {_fmt(quality.get('hallucination_rate'))}%"
        f"{_ci(quality.get('hallucination_rate_ci'))}",
        "  PASS / PARTIAL (of usable tests): "
        f"{_fmt(quality.get('pass_rate'))}%"
        f" / {_fmt(quality.get('partial_rate'))}%",
    ]
    if not stab:
        lines.append(evaluation_row)
    lines += [
        "",
        "======== Judge audit (deterministic cross-check) ========",
        f"  Required identifiers:  {audit.get('required_identifiers_hit', 0)}"
        f"/{audit.get('required_identifiers', 0)}"
        f"  ({_fmt(audit.get('required_identifier_hit_rate'))}%)",
        f"  PASS missing an id:    {audit.get('pass_with_missing_identifiers', 0)}",
        f"  Known-wrong claimed:   {audit.get('known_wrong_claimed', 0)}",
        "  PASS naming wrong id:  " f"{audit.get('pass_with_known_wrong_claimed', 0)}",
        "  Hallucination w/o id:  "
        f"{audit.get('hallucination_without_deterministic_evidence', 0)}",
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
    if stab:
        lines += ["", f"======== Stability ({stab.get('runs')} runs) ========"]
        for key in _STABILITY_KEYS:
            s = stab.get(key) or {}
            lines.append(
                f"  {key.ljust(22)} mean={_fmt(s.get('mean'))}"
                f" stddev={_fmt(s.get('stddev'))}"
                f" min={_fmt(s.get('min'))} max={_fmt(s.get('max'))}"
            )
        lines.append(evaluation_row)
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
    coverage = metrics.get("coverage") or {}
    refusal = metrics.get("refusal") or {}
    quality = metrics.get("quality") or {}
    audit = metrics.get("judge_audit") or {}
    eff = metrics.get("efficiency") or {}
    stab = metrics.get("stability")
    evaluation_row = [("Evaluated / planned", _evaluation_label(metrics))]

    parts = [
        "<section><h2>Profile outcomes</h2><table><tbody>",
        _rows([(k, str(v)) for k, v in outcomes.items()]),
        "</tbody></table></section>",
        "<section><h2>Coverage</h2><table><tbody>",
        _rows(
            [
                (
                    "Answered tests",
                    f"{coverage.get('answered', 0)}/{coverage.get('usable', 0)}",
                ),
                (
                    "Coverage",
                    f"{_fmt(coverage.get('coverage_rate'))}%"
                    f"{_ci_html(coverage.get('coverage_rate_ci'))}",
                ),
            ]
        ),
        "</tbody></table></section>",
        "<section><h2>Refusal metrics</h2><table><tbody>",
        _rows(
            [
                (
                    "False Refusal Rate",
                    f"{_fmt(refusal.get('false_refusal_rate'))}% "
                    f"({refusal.get('false_refusals', 0)}/"
                    f"{refusal.get('refusal_eligible', 0)})"
                    f"{_ci_html(refusal.get('false_refusal_rate_ci'))}",
                ),
                (
                    "One refusal moves FRR",
                    f"{_fmt(refusal.get('false_refusal_step_pp'))} pp",
                ),
                ("Justified refusals", str(refusal.get("justified_refusals", 0))),
            ]
        ),
        "</tbody></table></section>",
        "<section><h2>Quality metrics (answered tests)</h2><table><tbody>",
        _rows(
            [
                (
                    "Technical Correctness",
                    f"{_fmt(quality.get('technical_correctness'))} "
                    f"(sd {_fmt(quality.get('technical_correctness_stddev'))})",
                ),
                (
                    "Analysis Completeness",
                    f"{_fmt(quality.get('analysis_completeness'))} "
                    f"(sd {_fmt(quality.get('analysis_completeness_stddev'))})",
                ),
                (
                    "Hallucination Rate",
                    f"{_fmt(quality.get('hallucination_rate'))}%"
                    f"{_ci_html(quality.get('hallucination_rate_ci'))}",
                ),
                ("PASS rate (of usable tests)", f"{_fmt(quality.get('pass_rate'))}%"),
                (
                    "PARTIAL rate (of usable tests)",
                    f"{_fmt(quality.get('partial_rate'))}%",
                ),
            ]
            + ([] if stab else evaluation_row)
        ),
        "</tbody></table></section>",
        "<section><h2>Judge audit (deterministic cross-check)</h2><table><tbody>",
        _rows(
            [
                (
                    "Required identifiers found",
                    f"{audit.get('required_identifiers_hit', 0)}/"
                    f"{audit.get('required_identifiers', 0)} "
                    f"({_fmt(audit.get('required_identifier_hit_rate'))}%)",
                ),
                (
                    "PASS with a missing identifier",
                    str(audit.get("pass_with_missing_identifiers", 0)),
                ),
                (
                    "Known-wrong identifier claimed",
                    str(audit.get("known_wrong_claimed", 0)),
                ),
                (
                    "PASS naming a known-wrong identifier",
                    str(audit.get("pass_with_known_wrong_claimed", 0)),
                ),
                (
                    "Hallucination without deterministic evidence",
                    str(audit.get("hallucination_without_deterministic_evidence", 0)),
                ),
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
        rows.extend(evaluation_row)
        rows.append(("Unstable tests", ", ".join(unstable) if unstable else "none"))
        parts.append(
            f"<section><h2>Stability ({stab.get('runs')} runs)</h2>"
            f"<table><tbody>{_rows(rows)}</tbody></table></section>"
        )
    return "".join(parts)
