"""Write benchmark.json."""

from __future__ import annotations

import json
from pathlib import Path

from benchmark.core.models import BenchmarkResult


def write_benchmark_json(path: Path, result: BenchmarkResult) -> None:
    path.write_text(
        json.dumps(result.to_dict(), ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
