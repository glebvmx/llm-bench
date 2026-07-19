"""Score aggregation: Validation 40% + Knowledge 40% + Performance 20%."""

from __future__ import annotations

from benchmark.core.config import Config
from benchmark.core.models import (
    BenchmarkResult,
    CompileRateEntry,
    TestResult,
)

ARTIFACT_VALIDATORS = frozenset({"go", "terraform", "kubernetes", "ansible"})

# Removed from the professional suite — never count in scores/compare/reports
# even if legacy artifacts still exist on disk.
EXCLUDED_TEST_NAMES = frozenset({"hello", "kindzadza", "connectivity"})


def is_rated(t: TestResult) -> bool:
    """True if the test contributes to Final / Knowledge / Validation / Perf."""
    if t.exclude_from_rating or t.smoke:
        return False
    if t.name in EXCLUDED_TEST_NAMES:
        return False
    if t.category == "smoke":
        return False
    return True


def is_knowledge_test(t: TestResult) -> bool:
    """True for text tasks with no objective tool — the only tests judged."""
    return is_rated(t) and t.validator in {"none", ""}


def _round2(x: float) -> float:
    return round(x + 1e-12, 2)


def compute_compile_rate(tests: list[TestResult]) -> dict[str, CompileRateEntry]:
    """Per-validator PASS counts among rated artifact tests (PASS/FAIL only)."""
    buckets: dict[str, list[str]] = {
        "go": [],
        "terraform": [],
        "kubernetes": [],
        "ansible": [],
    }
    for t in tests:
        if not is_rated(t):
            continue
        if t.validator not in buckets:
            continue
        status = t.compile if t.validator == "go" else t.validate
        if status in {"PASS", "FAIL"}:
            buckets[t.validator].append(status)

    out: dict[str, CompileRateEntry] = {}
    for name, statuses in buckets.items():
        if not statuses:
            continue
        out[name] = CompileRateEntry(
            passed=sum(1 for s in statuses if s == "PASS"),
            total=len(statuses),
        )
    return out


def validation_score(tests: list[TestResult]) -> float | None:
    rated = [t for t in tests if is_rated(t) and t.validator in ARTIFACT_VALIDATORS]
    counted: list[str] = []
    for t in rated:
        status = t.compile if t.validator == "go" else t.validate
        if status in {"PASS", "FAIL"}:
            counted.append(status)
        # N/A intentionally excluded — coverage reported separately
    if not counted:
        return None
    return _round2(100.0 * sum(1 for s in counted if s == "PASS") / len(counted))


def knowledge_score(tests: list[TestResult]) -> float | None:
    """Average judge score over knowledge tests only (validator == none).

    Artifact tests are validated by real tools and never contribute here,
    even if legacy JSON carries a judge verdict for them.
    """
    scores = [
        t.judge.score for t in tests if is_knowledge_test(t) and t.judge is not None
    ]
    if not scores:
        return None
    # Scale 0–10 → 0–100
    return _round2(100.0 * (sum(scores) / len(scores)) / 10.0)


def performance_score(tests: list[TestResult], ref_tps: float) -> float | None:
    rates = [
        t.tokens_per_sec
        for t in tests
        if is_rated(t) and t.tokens_per_sec is not None and t.tokens_per_sec > 0
    ]
    if not rates:
        latencies = [
            t.duration_sec for t in tests if is_rated(t) and t.duration_sec > 0
        ]
        if not latencies:
            return None
        avg = sum(latencies) / len(latencies)
        return _round2(min(100.0, max(0.0, 100.0 * (15.0 / avg))))
    avg_tps = sum(rates) / len(rates)
    if ref_tps <= 0:
        ref_tps = 75.0
    # Linear vs reference; saturates at 100 when tok/s ≥ ref.
    # Measure with workers=1 for comparable numbers (runner warns otherwise).
    return _round2(min(100.0, 100.0 * (avg_tps / ref_tps)))


def final_score(
    validation: float | None,
    knowledge: float | None,
    performance: float | None,
    *,
    no_judge: bool,
) -> tuple[float | None, str]:
    """Return (final, scoring_mode).

    Incomplete modes never claim a full comparable 100 without Knowledge.
    """
    if no_judge or knowledge is None:
        parts: list[tuple[float, float]] = []
        if validation is not None:
            parts.append((validation, 0.5))
        if performance is not None:
            parts.append((performance, 0.5))
        if not parts:
            return None, "incomplete"
        wsum = sum(w for _, w in parts)
        score = sum(v * w for v, w in parts) / wsum
        # Cap incomplete finals so they are not comparable to full runs at 100
        return _round2(min(score, 80.0)), "no_judge"

    v = validation if validation is not None else 0.0
    k = knowledge
    p = performance if performance is not None else 0.0
    if validation is None:
        score = 0.5 * k + 0.5 * p
        return _round2(min(score, 85.0)), "no_validation"
    score = 0.40 * v + 0.40 * k + 0.20 * p
    return _round2(score), "full"


def average_latency(tests: list[TestResult]) -> float:
    rated = [t.duration_sec for t in tests if is_rated(t)]
    if not rated:
        return 0.0
    return _round2(sum(rated) / len(rated))


def performance_stats(tests: list[TestResult]) -> dict[str, object]:
    """Objective performance breakdown for reports and console output."""
    rated = [t for t in tests if is_rated(t) and t.duration_sec > 0]
    if not rated:
        return {}
    tps = [t.tokens_per_sec for t in rated if t.tokens_per_sec and t.tokens_per_sec > 0]
    slowest = max(rated, key=lambda t: t.duration_sec)
    fastest = min(rated, key=lambda t: t.duration_sec)
    return {
        "avg_latency_sec": _round2(sum(t.duration_sec for t in rated) / len(rated)),
        "avg_tokens_per_sec": _round2(sum(tps) / len(tps)) if tps else None,
        "slowest": {"name": slowest.name, "duration_sec": slowest.duration_sec},
        "fastest": {"name": fastest.name, "duration_sec": fastest.duration_sec},
    }


def validator_coverage(tests: list[TestResult]) -> dict[str, str]:
    """Map validator → dominant status among rated tests (for report honesty)."""
    cov: dict[str, list[str]] = {}
    for t in tests:
        if not is_rated(t) or t.validator not in ARTIFACT_VALIDATORS:
            continue
        status = t.compile if t.validator == "go" else t.validate
        cov.setdefault(t.validator, []).append(status)
    out: dict[str, str] = {}
    for name, statuses in cov.items():
        if all(s == "N/A" for s in statuses):
            out[name] = "N/A"
        elif any(s == "N/A" for s in statuses):
            out[name] = "partial"
        else:
            out[name] = "ok"
    return out


def build_benchmark_result(
    *,
    model: str,
    version: str,
    date: str,
    tests: list[TestResult],
    config: Config,
    judge_model: str | None,
    backend: str,
) -> BenchmarkResult:
    # Professional suite only — drop smoke / removed cultural probes from artifacts
    rated_tests = [t for t in tests if is_rated(t)]
    v = validation_score(rated_tests)
    k = None if config.no_judge else knowledge_score(rated_tests)
    p = performance_score(rated_tests, config.perf_ref_tokens_per_sec)
    fin, mode = final_score(v, k, p, no_judge=config.no_judge)
    return BenchmarkResult(
        model=model,
        benchmark_version=version,
        date=date,
        knowledge_score=k,
        validation_score=v,
        performance_score=p,
        final_score=fin,
        compile_rate=compute_compile_rate(rated_tests),
        average_latency_sec=average_latency(rated_tests),
        scoring_mode=mode,
        tests=rated_tests,
        judge_model=judge_model,
        backend=backend,
        validator_coverage=validator_coverage(rated_tests),
    )
