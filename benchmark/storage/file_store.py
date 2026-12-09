"""Filesystem run store: per-test JSON/txt + benchmark.json + report.md/html."""

from __future__ import annotations

import json
from datetime import datetime
from pathlib import Path
from typing import Any

from benchmark.core.config import sanitize_test_name
from benchmark.core.models import BenchmarkResult, TestResult
from benchmark.report.html import write_report_html
from benchmark.report.json_report import write_benchmark_json
from benchmark.report.markdown import write_report_md

_RESERVED = {"benchmark.json", "report.json", "judge.json"}


class FileRunStore:
    """Writes under ``results/<model>/``. SQLite can implement the same protocol later."""

    def __init__(self, model_dir: Path) -> None:
        self.model_dir = model_dir
        self.model_dir.mkdir(parents=True, exist_ok=True)

    def load_tests(self) -> dict[str, dict[str, Any]]:
        """Stored per-test payloads keyed by sanitised test name."""
        out: dict[str, dict[str, Any]] = {}
        for path in sorted(self.model_dir.glob("*.json")):
            if path.name in _RESERVED or path.name.endswith(".judge.json"):
                continue
            try:
                data = json.loads(path.read_text(encoding="utf-8"))
            except (OSError, ValueError):
                continue
            if not isinstance(data, dict) or not data.get("name"):
                continue
            out[sanitize_test_name(str(data["name"]))] = data
        return out

    def load_benchmark(self) -> dict[str, Any] | None:
        """Stored benchmark.json payload, if the model has been benchmarked."""
        path = self.model_dir / "benchmark.json"
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            return None
        return data if isinstance(data, dict) else None

    def save_test(
        self,
        result: TestResult,
        *,
        model: str,
        write_validate_log: bool = True,
        date: str | None = None,
    ) -> None:
        name = sanitize_test_name(result.name)
        stamp = date or datetime.now().strftime("%Y-%m-%d %H:%M:%S")
        txt = self.model_dir / f"{name}.txt"
        txt.write_text(
            (
                f"model: {model}\n"
                f"date: {stamp}\n"
                f"test: {name}\n"
                f"category: {result.category}\n"
                f"duration_sec: {result.duration_sec}\n"
                f"chars: {result.chars}\n\n"
                f"=== PROMPT ===\n{result.prompt}\n\n"
                f"=== RESPONSE ===\n{result.response}\n"
            ),
            encoding="utf-8",
        )
        payload = result.to_dict()
        payload["name"] = name
        payload["model"] = model
        payload["date"] = stamp
        (self.model_dir / f"{name}.json").write_text(
            json.dumps(payload, ensure_ascii=False, indent=2) + "\n",
            encoding="utf-8",
        )
        sidecar = self.model_dir / f"{name}.judge.json"
        if result.judge is not None:
            verdict = result.judge.to_dict()
            verdict["judge_model"] = result.judge_model
            sidecar.write_text(
                json.dumps(verdict, ensure_ascii=False, indent=2) + "\n",
                encoding="utf-8",
            )
        elif sidecar.exists():
            # A verdict from an earlier run must not outlive the result it described.
            sidecar.unlink()
        if write_validate_log and result.validation_log:
            (self.model_dir / f"{name}.validate.log").write_text(
                result.validation_log, encoding="utf-8"
            )

    def save_benchmark(self, result: BenchmarkResult) -> None:
        write_benchmark_json(self.model_dir / "benchmark.json", result)
        write_benchmark_json(self.model_dir / "report.json", result)
        write_report_md(self.model_dir / "report.md", result)
        write_report_html(self.model_dir / "report.html", result)
