"""Markdown report writer: objective-first, fully detailed, nothing truncated."""

from __future__ import annotations

from pathlib import Path

from benchmark.core.models import BenchmarkResult, TestResult
from benchmark.core.scoring import (
    ARTIFACT_VALIDATORS,
    is_knowledge_test,
    performance_stats,
)
from benchmark.validators.extract import blocks_or_whole

# Fence languages per validator, used to show exactly what was extracted.
VALIDATOR_LANGUAGES: dict[str, list[str]] = {
    "go": ["go", "golang"],
    "terraform": ["hcl", "terraform", "tf"],
    "kubernetes": ["yaml", "yml", "kubernetes"],
}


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


def _fence(text: str, lang: str = "") -> list[str]:
    """Wrap text in a fence that cannot be broken by inner backticks."""
    body = text if text.endswith("\n") else text + "\n"
    ticks = "```"
    while ticks in body:
        ticks += "`"
    return [f"{ticks}{lang}", body.rstrip("\n"), ticks]


def _summary_sections(result: BenchmarkResult, rated: list[TestResult]) -> list[str]:
    lines: list[str] = []

    # --- Validation: objective tools only ---
    lines.append("## Validation (objective tools)")
    lines.append("")
    if result.compile_rate:
        lines.append("| Validator | Passed |")
        lines.append("|-----------|--------|")
        for name, entry in sorted(result.compile_rate.items()):
            lines.append(f"| {name} | {entry.as_fraction()} |")
    else:
        lines.append("_No artifact tests_")
    if result.validator_coverage:
        cov = ", ".join(
            f"{k}={v}" for k, v in sorted(result.validator_coverage.items())
        )
        lines.append("")
        lines.append(f"Coverage: {cov}")
    lines.append("")
    lines.append(f"**Validation score:** {_fmt_score(result.validation_score)}")
    lines.append("")

    # --- Knowledge: judge only where no tool exists ---
    lines.append("## Knowledge (judge, text tasks only)")
    lines.append("")
    knowledge = [t for t in rated if is_knowledge_test(t)]
    if knowledge:
        lines.append("| Test | Judge score |")
        lines.append("|------|-------------|")
        for t in knowledge:
            score = str(t.judge.score) if t.judge else "n/a"
            lines.append(f"| {t.name} | {score} |")
    else:
        lines.append("_No knowledge tests_")
    lines.append("")
    lines.append(f"**Knowledge score:** {_fmt_score(result.knowledge_score)}")
    lines.append("")

    # --- Performance ---
    lines.append("## Performance")
    lines.append("")
    stats = performance_stats(rated)
    if stats:
        lines.append(f"- **Average latency:** {stats['avg_latency_sec']}s")
        tps = stats.get("avg_tokens_per_sec")
        lines.append(f"- **Average tokens/sec:** {tps if tps is not None else 'n/a'}")
        slow = stats["slowest"]
        fast = stats["fastest"]
        lines.append(f"- **Slowest test:** {slow['name']} ({slow['duration_sec']}s)")  # type: ignore[index]
        lines.append(f"- **Fastest test:** {fast['name']} ({fast['duration_sec']}s)")  # type: ignore[index]
    else:
        lines.append("_No timing data_")
    lines.append("")
    lines.append(f"**Performance score:** {_fmt_score(result.performance_score)}")
    lines.append("")
    return lines


def _test_section(t: TestResult) -> list[str]:
    lines: list[str] = []
    lines.append(f"### `{t.name}`")
    lines.append("")
    lines.append(f"- **Category:** {t.category}")
    lines.append(f"- **Validator:** {t.validator}")
    lines.append(f"- **Duration:** {t.duration_sec}s")
    if t.tokens_per_sec is not None:
        lines.append(f"- **Tokens/sec:** {t.tokens_per_sec}")
    lines.append(f"- **Exit code:** {t.exit_code}")
    lines.append("")

    # Per-test verdict triple
    lines.append(f"**Validation:** {_validation_status(t)}")
    if t.judge is not None:
        lines.append(f"**Knowledge:** {t.judge.score}/10")
    else:
        lines.append("**Knowledge:** N/A")
    lines.append(f"**Performance:** {t.duration_sec}s")
    lines.append(f"**Overall:** {t.result}")
    lines.append("")

    lines.append("#### Prompt")
    lines.append("")
    lines.extend(_fence(t.prompt))
    lines.append("")

    lines.append("#### Full model response")
    lines.append("")
    lines.extend(_fence(t.response))
    lines.append("")

    if t.validator in ARTIFACT_VALIDATORS:
        langs = VALIDATOR_LANGUAGES.get(t.validator, [])
        blocks = blocks_or_whole(t.response, langs)
        lines.append("#### Extracted code blocks")
        lines.append("")
        if blocks:
            for i, block in enumerate(blocks, start=1):
                lines.append(f"**Block {i}/{len(blocks)}**")
                lines.append("")
                lines.extend(_fence(block, langs[0] if langs else ""))
                lines.append("")
        else:
            lines.append("_No matching code blocks extracted_")
            lines.append("")

        lines.append("#### Validation stages")
        lines.append("")
        details = t.validator_details or {}
        stage_blocks = details.get("blocks") or ([details] if details else [])
        for bi, block in enumerate(stage_blocks, start=1):
            if len(stage_blocks) > 1:
                lines.append(f"**Block {bi}**")
                lines.append("")
            for stage in ("init", "fmt", "validate"):
                info = block.get(stage) or {}
                if not info:
                    continue
                lines.append(
                    f"- **{stage.capitalize()}:** `{info.get('status', 'n/a')}`"
                )
                if info.get("reason_code"):
                    lines.append(
                        f"  - reason: `{info.get('reason_code')}` — {info.get('reason', '')}"
                    )
                if info.get("duration_sec") is not None:
                    lines.append(f"  - duration: {info['duration_sec']}s")
            sem = block.get("semantic_validation") or details.get("semantic_validation")
            if sem:
                lines.append(f"- **Semantic validation:** `{sem}`")
            providers = block.get("providers") or []
            if providers:
                lines.append(
                    f"- **Providers:** {', '.join(f'`{p}`' for p in providers)}"
                )
        if not stage_blocks:
            lines.append("_Stage breakdown not available; see full log below_")
        lines.append("")

        lines.append("#### Full validation output (stdout + stderr)")
        lines.append("")
        if t.validation_log:
            lines.extend(_fence(t.validation_log))
        else:
            lines.append("_empty_")
        lines.append("")

    if t.judge is not None:
        lines.append("#### Judge")
        lines.append("")
        lines.append(f"- **Score:** {t.judge.score}/10")
        lines.append(f"- **Hallucination:** {'yes' if t.judge.hallucination else 'no'}")
        lines.append(f"- **Reason:** {t.judge.reason}")
        if t.judge.completeness is not None:
            lines.append(f"- **Completeness:** {t.judge.completeness}")
        if t.judge.technical_accuracy is not None:
            lines.append(f"- **Technical accuracy:** {t.judge.technical_accuracy}")
        if t.judge.issues:
            lines.append("- **Issues:**")
            for issue in t.judge.issues:
                lines.append(f"  - {issue}")
        lines.append("")

    if t.warnings:
        lines.append("#### Warnings")
        lines.append("")
        for w in t.warnings:
            lines.append(f"- {w}")
        lines.append("")

    lines.append("---")
    lines.append("")
    return lines


def write_report_md(path: Path, result: BenchmarkResult) -> None:
    rated = result.tests

    lines: list[str] = []
    lines.append("# LLM Bench Report")
    lines.append("")
    lines.append("## Summary")
    lines.append("")
    lines.append(f"- **Model:** `{result.model}`")
    lines.append(f"- **Benchmark version:** {result.benchmark_version}")
    lines.append(f"- **Date:** {result.date}")
    lines.append(f"- **Backend:** {result.backend}")
    if result.judge_model:
        lines.append(
            f"- **Judge model:** `{result.judge_model}` (knowledge tests only)"
        )
    lines.append(f"- **Scoring mode:** {result.scoring_mode}")
    lines.append(
        f"- **Comparable:** {'yes' if result.comparable else 'NO — see notes'}"
    )
    lines.append(f"- **Final score:** {_fmt_score(result.final_score)}")
    lines.append("")

    lines.extend(_summary_sections(result, rated))

    if result.profile_metrics:
        from benchmark.report.profile import profile_lines

        lines.append("## Profile metrics")
        lines.append("")
        lines.append("```")
        lines.extend(profile_lines(result.profile_metrics)[1:])
        lines.append("```")
        lines.append("")

    # Compact overview table
    lines.append("## Tests overview")
    lines.append("")
    lines.append("| Test | Category | Time | Validation | Knowledge | Overall |")
    lines.append("|------|----------|------|------------|-----------|---------|")
    for t in rated:
        knowledge = f"{t.judge.score}/10" if t.judge else "N/A"
        lines.append(
            f"| {t.name} | {t.category} | {t.duration_sec}s | "
            f"{_validation_status(t)} | {knowledge} | {t.result} |"
        )
    lines.append("")

    failed = [t for t in rated if t.result == "FAIL"]
    lines.append("## Failed tests")
    lines.append("")
    if not failed:
        lines.append("_None_")
    else:
        for t in failed:
            reason_bits = []
            if t.compile == "FAIL":
                reason_bits.append("compile")
            if t.validate == "FAIL":
                reason_bits.append("validate")
            if t.judge and t.judge.score < 5:
                reason_bits.append(f"judge={t.judge.score}")
            if t.exit_code != 0:
                reason_bits.append("generation")
            why = ", ".join(reason_bits) if reason_bits else "see details"
            lines.append(f"- **{t.name}** ({t.category}): {why}")
    lines.append("")

    if result.notes:
        lines.append("## Notes")
        lines.append("")
        for n in result.notes:
            lines.append(f"- {n}")
        lines.append("")

    warnings: list[str] = []
    seen: set[str] = set()
    for t in rated:
        for w in t.warnings:
            entry = f"- `{t.name}`: {w}"
            if entry not in seen:
                warnings.append(entry)
                seen.add(entry)
    lines.append("## Warnings")
    lines.append("")
    if not warnings:
        lines.append("_None_")
    else:
        lines.extend(warnings)
    lines.append("")

    # Full per-test detail — nothing truncated, nothing hidden
    lines.append("## Test details")
    lines.append("")
    for t in rated:
        lines.extend(_test_section(t))

    path.write_text("\n".join(lines), encoding="utf-8")
