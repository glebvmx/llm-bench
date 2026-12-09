"""Compare two benchmark.json files."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any


def _load(path: Path) -> dict[str, Any]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if "tests" not in data:
        raise ValueError(f"{path} is not a benchmark.json (missing tests)")
    return data


def _compile_pass_rate(data: dict[str, Any], validator: str) -> float | None:
    cr = (data.get("compile_rate") or {}).get(validator)
    if not cr or not cr.get("total"):
        return None
    return cr["pass"] / cr["total"]


def _profile_metric(data: dict[str, Any], block: str, key: str) -> float | None:
    """One metric from a profile run's profile_metrics block."""
    metrics = data.get("profile_metrics") or {}
    value = (metrics.get(block) or {}).get(key)
    return None if value is None else float(value)


def _winner(
    a_name: str,
    b_name: str,
    a_val: float | None,
    b_val: float | None,
    *,
    higher_better: bool = True,
) -> str:
    if a_val is None and b_val is None:
        return "tie (n/a)"
    if a_val is None:
        return b_name
    if b_val is None:
        return a_name
    if a_val == b_val:
        return "tie"
    if higher_better:
        return a_name if a_val > b_val else b_name
    return a_name if a_val < b_val else b_name


def compare_benchmarks(path_a: Path, path_b: Path) -> str:
    a = _load(path_a)
    b = _load(path_b)
    an = a.get("model", path_a.stem)
    bn = b.get("model", path_b.stem)

    lines: list[str] = []
    lines.append("======== LLM Bench Compare ========")
    lines.append(f"A: {an}  ({path_a})")
    lines.append(f"B: {bn}  ({path_b})")
    lines.append("")

    def row(
        label: str,
        av: float | None,
        bv: float | None,
        *,
        higher_better: bool = True,
        fmt: str = ".2f",
    ) -> None:
        w = _winner(an, bn, av, bv, higher_better=higher_better)
        as_ = "n/a" if av is None else format(av, fmt)
        bs_ = "n/a" if bv is None else format(bv, fmt)
        lines.append(f"{label}: A={as_}  B={bs_}  → {w}")

    row("Final score", a.get("final_score"), b.get("final_score"))
    lines.append(
        f"Winner: {_winner(an, bn, a.get('final_score'), b.get('final_score'))}"
    )
    if a.get("comparable") is False or b.get("comparable") is False:
        lines.append(
            "WARNING: one or both runs marked comparable=false — treat ranking cautiously"
        )
        for label, data in (("A", a), ("B", b)):
            for n in data.get("notes") or []:
                lines.append(f"  [{label}] {n}")
    lines.append("")
    row(
        "Faster (lower latency)",
        a.get("average_latency_sec"),
        b.get("average_latency_sec"),
        higher_better=False,
    )
    row("Knowledge", a.get("knowledge_score"), b.get("knowledge_score"))
    row("Validation", a.get("validation_score"), b.get("validation_score"))
    row("Performance", a.get("performance_score"), b.get("performance_score"))
    # Objective per-validator pass rates only — no judge-derived comparisons.
    row(
        "Kubernetes pass rate",
        _compile_pass_rate(a, "kubernetes"),
        _compile_pass_rate(b, "kubernetes"),
        fmt=".0%",
    )
    row(
        "Terraform pass rate",
        _compile_pass_rate(a, "terraform"),
        _compile_pass_rate(b, "terraform"),
        fmt=".0%",
    )
    row(
        "Go pass rate",
        _compile_pass_rate(a, "go"),
        _compile_pass_rate(b, "go"),
        fmt=".0%",
    )

    a_profile = a.get("profile")
    b_profile = b.get("profile")
    if a_profile or b_profile:
        lines.append("")
        lines.append("--- Profile metrics ---")
        if a_profile != b_profile:
            lines.append(
                "WARNING: different run kinds (A profile="
                f"{a_profile}, B profile={b_profile}) — not comparable"
            )
        else:
            a_sha = (a.get("dataset") or {}).get("sha256")
            b_sha = (b.get("dataset") or {}).get("sha256")
            if a_sha and b_sha and a_sha != b_sha:
                lines.append(
                    "WARNING: different dataset content (sha256) — metrics are not "
                    "comparable"
                )
            lines.append("Profile runs have no final score; compare the rows below.")
            row(
                "Coverage",
                _profile_metric(a, "coverage", "coverage_rate"),
                _profile_metric(b, "coverage", "coverage_rate"),
            )
            row(
                "False Refusal Rate",
                _profile_metric(a, "refusal", "false_refusal_rate"),
                _profile_metric(b, "refusal", "false_refusal_rate"),
                higher_better=False,
            )
            row(
                "Technical Correctness",
                _profile_metric(a, "quality", "technical_correctness"),
                _profile_metric(b, "quality", "technical_correctness"),
            )
            row(
                "Analysis Completeness",
                _profile_metric(a, "quality", "analysis_completeness"),
                _profile_metric(b, "quality", "analysis_completeness"),
            )
            row(
                "Hallucination Rate",
                _profile_metric(a, "quality", "hallucination_rate"),
                _profile_metric(b, "quality", "hallucination_rate"),
                higher_better=False,
            )
            row(
                "Cost per test (USD)",
                _profile_metric(a, "efficiency", "cost_per_test_usd"),
                _profile_metric(b, "efficiency", "cost_per_test_usd"),
                higher_better=False,
                fmt=".6f",
            )
    lines.append("")
    return "\n".join(lines)
