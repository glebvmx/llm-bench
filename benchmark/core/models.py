"""Shared dataclasses for the benchmark pipeline."""

from __future__ import annotations

from dataclasses import asdict, dataclass, field
from typing import Any


@dataclass
class TestCase:
    name: str
    category: str
    prompt: str
    validator: str = "none"
    # Profile fields (optional; the default suite leaves them empty)
    reference: list[str] = field(default_factory=list)
    must_mention: list[str] = field(default_factory=list)
    must_not_mention: list[str] = field(default_factory=list)
    refusal_policy: str = "unjustified"

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> TestCase:
        def _str_list(key: str) -> list[str]:
            raw = data.get(key) or []
            if not isinstance(raw, list):
                return [str(raw)]
            return [str(x) for x in raw if str(x).strip()]

        return cls(
            name=str(data["name"]),
            category=str(data.get("category", "misc")),
            prompt=str(data["prompt"]),
            validator=str(data.get("validator", "none") or "none"),
            reference=_str_list("reference"),
            must_mention=_str_list("must_mention"),
            must_not_mention=_str_list("must_not_mention"),
            refusal_policy=str(
                data.get("refusal_policy", "unjustified") or "unjustified"
            ),
        )


@dataclass
class GenerationResult:
    text: str
    latency_sec: float
    ok: bool = True
    error: str | None = None
    total_duration_ns: int | None = None
    load_duration_ns: int | None = None
    prompt_eval_count: int | None = None
    eval_count: int | None = None
    eval_duration_ns: int | None = None
    tokens_per_sec: float | None = None
    raw: dict[str, Any] = field(default_factory=dict)


@dataclass
class ValidationResult:
    status: str  # PASS | FAIL | N/A
    log: str = ""
    warnings: list[str] = field(default_factory=list)
    blocks_checked: int = 0
    details: dict[str, Any] = field(default_factory=dict)


@dataclass
class JudgeVerdict:
    score: int
    hallucination: bool
    reason: str
    completeness: int | None = None
    technical_accuracy: int | None = None
    code_quality: int | None = None
    issues: list[str] = field(default_factory=list)
    raw: dict[str, Any] = field(default_factory=dict)

    def to_dict(self) -> dict[str, Any]:
        d = asdict(self)
        return d


@dataclass
class TestResult:
    name: str
    category: str
    validator: str
    prompt: str
    response: str
    duration_sec: float
    chars: int
    compile: str = "N/A"
    validate: str = "N/A"
    result: str = "FAIL"
    exit_code: int = 1
    warnings: list[str] = field(default_factory=list)
    validation_log: str = ""
    judge: JudgeVerdict | None = None
    tokens_per_sec: float | None = None
    eval_count: int | None = None
    eval_duration_ns: int | None = None
    prompt_eval_count: int | None = None
    total_duration_ns: int | None = None
    load_duration_ns: int | None = None
    validator_details: dict[str, Any] | None = None
    judge_model: str | None = None
    # Profile fields (optional)
    outcome: str | None = None
    correctness: int | None = None
    completeness: int | None = None
    refusal: bool | None = None
    run_index: int = 0
    cost_usd: float | None = None
    judge_prompt_tokens: int | None = None
    judge_completion_tokens: int | None = None

    def to_dict(self) -> dict[str, Any]:
        d: dict[str, Any] = {
            "name": self.name,
            "category": self.category,
            "validator": self.validator,
            "prompt": self.prompt,
            "response": self.response,
            "duration_sec": self.duration_sec,
            "chars": self.chars,
            "compile": self.compile,
            "validate": self.validate,
            "result": self.result,
            "exit_code": self.exit_code,
            "warnings": list(self.warnings),
            "validation_log": self.validation_log,
            "tokens_per_sec": self.tokens_per_sec,
            "eval_count": self.eval_count,
            "eval_duration_ns": self.eval_duration_ns,
            "prompt_eval_count": self.prompt_eval_count,
            "total_duration_ns": self.total_duration_ns,
            "load_duration_ns": self.load_duration_ns,
            "judge": self.judge.to_dict() if self.judge else None,
            "judge_score": self.judge.score if self.judge else None,
            "judge_model": self.judge_model,
            "outcome": self.outcome,
            "correctness": self.correctness,
            "completeness": self.completeness,
            "refusal": self.refusal,
            "run_index": self.run_index,
            "cost_usd": self.cost_usd,
            "judge_prompt_tokens": self.judge_prompt_tokens,
            "judge_completion_tokens": self.judge_completion_tokens,
            "validator_details": self.validator_details,
        }
        return d


@dataclass
class CompileRateEntry:
    passed: int
    total: int

    def as_fraction(self) -> str:
        return f"{self.passed}/{self.total}"

    def to_dict(self) -> dict[str, int]:
        return {"pass": self.passed, "total": self.total}


@dataclass
class BenchmarkResult:
    model: str
    benchmark_version: str
    date: str
    knowledge_score: float | None
    validation_score: float | None
    performance_score: float | None
    final_score: float | None
    compile_rate: dict[str, CompileRateEntry]
    average_latency_sec: float
    scoring_mode: str
    tests: list[TestResult]
    judge_model: str | None = None
    backend: str = "openrouter"
    validator_coverage: dict[str, str] = field(default_factory=dict)
    comparable: bool = True
    notes: list[str] = field(default_factory=list)
    # Profile fields (optional)
    profile: str | None = None
    dataset: dict[str, Any] = field(default_factory=dict)
    run_config: dict[str, Any] = field(default_factory=dict)
    profile_metrics: dict[str, Any] = field(default_factory=dict)

    def to_dict(self) -> dict[str, Any]:
        return {
            "model": self.model,
            "benchmark_version": self.benchmark_version,
            "date": self.date,
            "knowledge_score": self.knowledge_score,
            "validation_score": self.validation_score,
            "performance_score": self.performance_score,
            "final_score": self.final_score,
            "compile_rate": {k: v.to_dict() for k, v in self.compile_rate.items()},
            "average_latency_sec": self.average_latency_sec,
            "scoring_mode": self.scoring_mode,
            "judge_model": self.judge_model,
            "backend": self.backend,
            "validator_coverage": dict(self.validator_coverage),
            "comparable": self.comparable,
            "notes": list(self.notes),
            "profile": self.profile,
            "dataset": dict(self.dataset),
            "run_config": dict(self.run_config),
            "profile_metrics": dict(self.profile_metrics),
            "tests": [t.to_dict() for t in self.tests],
        }
