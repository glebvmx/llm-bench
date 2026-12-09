"""Console rendering: objective-first summary + final-score leaderboard."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from benchmark.core.models import BenchmarkResult, TestResult
from benchmark.core.scoring import (
    ARTIFACT_VALIDATORS,
    is_knowledge_test,
    performance_stats,
)
from benchmark.report.profile import profile_lines


def _validation_cell(t: TestResult) -> str:
    if t.validator == "go":
        return t.compile
    if t.validator in ARTIFACT_VALIDATORS:
        return t.validate
    return "N/A"


def render_summary_sections(result: BenchmarkResult) -> str:
    """Three independent sections: Validation / Knowledge / Performance."""
    rated = result.tests
    lines: list[str] = []

    lines.append("======== Validation (objective tools) ========")
    if result.compile_rate:
        width = max(len(k) for k in result.compile_rate)
        for name, entry in sorted(result.compile_rate.items()):
            lines.append(f"  {name.ljust(width)}  {entry.as_fraction()}")
    else:
        lines.append("  (no artifact tests)")
    lines.append(f"  Score: {result.validation_score}")

    lines.append("")
    lines.append("======== Knowledge (judge, text tasks only) ========")
    knowledge = [t for t in rated if is_knowledge_test(t)]
    if knowledge:
        width = max(len(t.name) for t in knowledge)
        for t in knowledge:
            score = str(t.judge.score) if t.judge else "n/a"
            lines.append(f"  {t.name.ljust(width)}  {score}")
    else:
        lines.append("  (no knowledge tests)")
    lines.append(f"  Score: {result.knowledge_score}")

    lines.append("")
    lines.append("======== Performance ========")
    stats = performance_stats(rated)
    if stats:
        lines.append(f"  Average latency:    {stats['avg_latency_sec']}s")
        tps = stats.get("avg_tokens_per_sec")
        lines.append(f"  Average tokens/sec: {tps if tps is not None else 'n/a'}")
        slow = stats["slowest"]
        fast = stats["fastest"]
        lines.append(f"  Slowest test:       {slow['name']} ({slow['duration_sec']}s)")  # type: ignore[index]
        lines.append(f"  Fastest test:       {fast['name']} ({fast['duration_sec']}s)")  # type: ignore[index]
    else:
        lines.append("  (no timing data)")
    lines.append(f"  Score: {result.performance_score}")

    lines.extend(profile_lines(result.profile_metrics))

    return "\n".join(lines)


def render_test_details(result: BenchmarkResult) -> str:
    """Fixed-width per-test table for terminal output."""
    rated = result.tests
    rows: list[tuple[str, ...]] = [
        ("Test", "Category", "Time", "Validation", "Knowledge", "Overall")
    ]
    for t in rated:
        knowledge = f"{t.judge.score}/10" if t.judge else "N/A"
        rows.append(
            (
                t.name,
                t.category,
                f"{t.duration_sec}s",
                _validation_cell(t),
                knowledge,
                t.result,
            )
        )
    widths = [max(len(r[i]) for r in rows) for i in range(len(rows[0]))]

    def fmt(row: tuple[str, ...]) -> str:
        return "  ".join(cell.ljust(widths[i]) for i, cell in enumerate(row)).rstrip()

    lines: list[str] = []
    lines.append("======== Tests ========")
    lines.append(fmt(rows[0]))
    lines.append("  ".join("-" * w for w in widths))
    for row in rows[1:]:
        lines.append(fmt(row))

    failed = [t for t in rated if t.result == "FAIL"]
    if failed:
        lines.append("")
        lines.append("Failed:")
        for t in failed:
            bits = []
            if t.compile == "FAIL":
                bits.append("compile")
            if t.validate == "FAIL":
                bits.append("validate")
            if t.judge and t.judge.score < 5:
                bits.append(f"judge={t.judge.score}")
            if t.exit_code != 0:
                bits.append("generation")
            why = ", ".join(bits) if bits else "see artifacts"
            lines.append(f"  - {t.name} ({t.category}): {why}")

    warnings: list[str] = []
    seen: set[str] = set()
    for t in rated:
        for w in t.warnings:
            entry = f"  - {t.name}: {w}"
            if entry not in seen:
                warnings.append(entry)
                seen.add(entry)
    if warnings:
        lines.append("")
        lines.append("Warnings:")
        lines.extend(warnings)

    return "\n".join(lines)


def _load_summary(path: Path) -> dict[str, Any] | None:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return None
    if "final_score" not in data or "model" not in data:
        return None
    return data


def render_leaderboard(
    results_root: Path,
    current: BenchmarkResult,
) -> str:
    """Rank stored runs by final score only (no judge-derived columns)."""
    entries: list[dict[str, Any]] = []
    seen_models: set[str] = set()
    for bench_file in sorted(results_root.glob("*/benchmark.json")):
        data = _load_summary(bench_file)
        if data is None:
            continue
        entries.append(data)
        seen_models.add(str(data["model"]))
    if current.model not in seen_models:
        entries.append(current.to_dict())

    scored = [e for e in entries if e.get("final_score") is not None]
    if len(scored) < 2:
        return ""
    scored.sort(key=lambda e: float(e["final_score"]), reverse=True)

    lines: list[str] = []
    lines.append("======== Leaderboard (final score) ========")
    name_w = max(len(str(e["model"])) for e in scored)
    for i, e in enumerate(scored, start=1):
        marker = "  <- this run" if str(e["model"]) == current.model else ""
        flag = "" if e.get("comparable", True) else " [comparable=false]"
        lines.append(
            f"{i:>2}. {str(e['model']).ljust(name_w)}  "
            f"final={float(e['final_score']):6.2f}{flag}{marker}"
        )
    return "\n".join(lines)
