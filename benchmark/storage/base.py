"""Storage protocol — File now; SQLite/web later without changing runner."""

from __future__ import annotations

from typing import Protocol

from benchmark.core.models import BenchmarkResult, TestResult


class RunStore(Protocol):
    """Persistence seam for benchmark runs.

    Future: SQLiteRunStore, HTTP API for a web UI — same BenchmarkResult payload.
    """

    def save_test(self, result: TestResult, *, model: str) -> None: ...

    def save_benchmark(self, result: BenchmarkResult) -> None: ...
