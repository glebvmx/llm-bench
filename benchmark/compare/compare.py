"""Compare two benchmark.json files."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from benchmark.core.scoring import EXCLUDED_TEST_NAMES


def _is_rated_dict(t: dict[str, Any]) -> bool:
    if t.get("exclude_from_rating") or t.get("smoke"):
        return False
    if t.get("name") in EXCLUDED_TEST_NAMES:
        return False
    if t.get("category") == "smoke":
        return False
    return True


def _load(path: Path) -> dict[str, Any]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if "tests" not in data:
        raise ValueError(f"{path} is not a benchmark.json (missing tests)")
    # Drop removed / smoke tests so legacy JSON stays comparable
    data["tests"] = [t for t in data["tests"] if _is_rated_dict(t)]
    return data


def _compile_pass_rate(data: dict[str, Any], validator: str) -> float | None:
    cr = (data.get("compile_rate") or {}).get(validator)
    if not cr or not cr.get("total"):
        return None
    return cr["pass"] / cr["total"]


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
    row(
        "Ansible pass rate",
        _compile_pass_rate(a, "ansible"),
        _compile_pass_rate(b, "ansible"),
        fmt=".0%",
    )
    lines.append("")
    return "\n".join(lines)
