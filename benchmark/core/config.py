"""Runtime configuration from environment and CLI defaults."""

from __future__ import annotations

import os
import re
from dataclasses import dataclass, field
from pathlib import Path


def _env_int(name: str, default: int) -> int:
    raw = os.environ.get(name)
    if raw is None or raw.strip() == "":
        return default
    return int(raw)


def _env_float(name: str, default: float) -> float:
    raw = os.environ.get(name)
    if raw is None or raw.strip() == "":
        return default
    return float(raw)


def _env_int_optional(name: str) -> int | None:
    raw = os.environ.get(name)
    if raw is None or raw.strip() == "":
        return None
    return int(raw)


def _env_bool(name: str, default: bool) -> bool:
    raw = os.environ.get(name)
    if raw is None or raw.strip() == "":
        return default
    return raw.strip().lower() in {"1", "true", "yes", "on"}


def _resolve_judge_api_key(
    judge_backend: str | None, explicit: str | None
) -> str | None:
    """Judge key for a backend.

    Resolved on demand, because the CLI assigns ``judge_backend`` after the
    ``Config`` instance is built.
    """
    if explicit:
        return explicit
    teamo_key = (
        os.environ.get("TEAMOROUTER_API_KEY")
        if (judge_backend or "").strip().lower() == "teamorouter"
        else None
    )
    return (
        os.environ.get("LLM_BENCH_JUDGE_API_KEY")
        or teamo_key
        or os.environ.get("LLM_BENCH_API_KEY")
        or os.environ.get("OPENAI_API_KEY")
    )


@dataclass
class Config:
    """Benchmark run configuration."""

    root: Path = field(default_factory=lambda: Path(__file__).resolve().parents[2])
    tests_file: Path | None = None
    results_root: Path | None = None

    backend: str = "openrouter"
    backend_base_url: str | None = None
    api_key: str | None = None

    timeout_sec: float | None = None
    retries: int = 2
    retry_backoff_sec: float = 1.5
    workers: int = 1

    max_tokens: int | None = None
    judge_max_tokens: int | None = None
    perf_ref_tokens_per_sec: float = 75.0

    judge_model: str | None = None
    no_judge: bool = False
    allow_same_family_judge: bool = False
    # Separate judge transport (None = reuse DUT backend)
    judge_backend: str | None = None
    judge_base_url: str | None = None
    judge_api_key: str | None = None

    log_json: bool = False

    # Pinned inference parameters (sent only when set)
    temperature: float | None = None
    seed: int | None = None

    # Optional pricing in USD per 1M tokens, for cost per test
    price_in_per_1m: float | None = None
    price_out_per_1m: float | None = None
    judge_price_in_per_1m: float | None = None
    judge_price_out_per_1m: float | None = None

    # Benchmark profile (dataset + scoring rubric); None = default suite
    profile: str | None = None
    runs: int = 1

    _explicit_judge_api_key: bool = False

    def resolve_judge_api_key(self) -> str | None:
        """Judge key for the backend currently configured."""
        explicit = self.judge_api_key if self._explicit_judge_api_key else None
        return _resolve_judge_api_key(self.judge_backend, explicit)

    def __post_init__(self) -> None:
        if self.tests_file is None:
            self.tests_file = self.root / "tests.json"
        if self.results_root is None:
            self.results_root = self.root / "results"
        if self.timeout_sec is None:
            t = os.environ.get("LLM_BENCH_TIMEOUT")
            # Hard default: never hang forever on generation
            self.timeout_sec = float(t) if t else 300.0
        if self.judge_model is None:
            self.judge_model = os.environ.get("LLM_BENCH_JUDGE") or None
        if "LLM_BENCH_WORKERS" in os.environ:
            self.workers = _env_int("LLM_BENCH_WORKERS", self.workers)
        if "LLM_BENCH_RETRIES" in os.environ:
            self.retries = _env_int("LLM_BENCH_RETRIES", self.retries)
        if "LLM_BENCH_PERF_REF" in os.environ:
            self.perf_ref_tokens_per_sec = _env_float(
                "LLM_BENCH_PERF_REF", self.perf_ref_tokens_per_sec
            )
        if self.max_tokens is None:
            self.max_tokens = _env_int_optional("LLM_BENCH_MAX_TOKENS")
        if self.judge_max_tokens is None:
            self.judge_max_tokens = (
                _env_int_optional("LLM_BENCH_JUDGE_MAX_TOKENS") or self.max_tokens
            )
        if "LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE" in os.environ:
            self.allow_same_family_judge = _env_bool(
                "LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE", False
            )
        if self.temperature is None:
            t = os.environ.get("LLM_BENCH_TEMPERATURE")
            self.temperature = float(t) if t else None
        if self.seed is None:
            s = os.environ.get("LLM_BENCH_SEED")
            self.seed = int(s) if s else None
        if self.price_in_per_1m is None:
            v = os.environ.get("LLM_BENCH_PRICE_IN")
            self.price_in_per_1m = float(v) if v else None
        if self.price_out_per_1m is None:
            v = os.environ.get("LLM_BENCH_PRICE_OUT")
            self.price_out_per_1m = float(v) if v else None
        if self.judge_price_in_per_1m is None:
            v = os.environ.get("LLM_BENCH_JUDGE_PRICE_IN")
            self.judge_price_in_per_1m = float(v) if v else None
        if self.judge_price_out_per_1m is None:
            v = os.environ.get("LLM_BENCH_JUDGE_PRICE_OUT")
            self.judge_price_out_per_1m = float(v) if v else None
        if "LLM_BENCH_RUNS" in os.environ:
            self.runs = max(1, _env_int("LLM_BENCH_RUNS", self.runs))
        if self.profile is None:
            raw = os.environ.get("LLM_BENCH_PROFILE")
            self.profile = raw.strip() if raw and raw.strip() else None
        if self.backend_base_url is None:
            self.backend_base_url = os.environ.get("LLM_BENCH_BASE_URL") or None
        if self.api_key is None:
            self.api_key = os.environ.get("LLM_BENCH_API_KEY") or os.environ.get(
                "OPENAI_API_KEY"
            )
        if self.judge_backend is None:
            raw = os.environ.get("LLM_BENCH_JUDGE_BACKEND")
            self.judge_backend = raw.strip() if raw and raw.strip() else None
        if self.judge_base_url is None:
            self.judge_base_url = os.environ.get("LLM_BENCH_JUDGE_BASE_URL") or None
        self._explicit_judge_api_key = self.judge_api_key is not None
        self.judge_api_key = _resolve_judge_api_key(
            self.judge_backend, self.judge_api_key
        )


def sanitize_model(model: str) -> str:
    """Filesystem-safe model directory name (no path traversal)."""
    name = model.replace(":", "_").replace("/", "_").replace("\\", "_")
    name = name.replace("..", "_")
    # Strip any remaining path separators / absolute roots
    name = name.lstrip("/").lstrip("\\")
    if not name or name in {".", ".."}:
        name = "unknown_model"
    return name


def sanitize_test_name(name: str) -> str:
    """Basename-only safe test artifact name."""
    base = Path(name).name
    base = base.replace("..", "_").replace("/", "_").replace("\\", "_")
    if not base or base in {".", ".."}:
        return "unnamed"
    return base


def model_family(model: str) -> str:
    """Coarse family key for same-family judge detection."""
    m = model.lower().strip()
    # Drop registry prefixes / tags
    if "/" in m:
        m = m.split("/")[-1]
    m = m.split(":")[0]
    # Normalize separators so gemma-4 ≡ gemma4
    compact = m.replace("-", "").replace("_", "")
    families = (
        # All Qwen variants share one family for anti-bias policy
        ("qwen3coder", "qwen"),
        ("qwen25coder", "qwen"),
        ("qwen3", "qwen"),
        ("qwen25", "qwen"),
        ("qwen2", "qwen"),
        ("qwen", "qwen"),
        ("gemma4", "gemma"),
        ("gemma3", "gemma"),
        ("gemma2", "gemma"),
        ("gemma", "gemma"),
        ("llama33", "llama"),
        ("llama32", "llama"),
        ("llama31", "llama"),
        ("llama3", "llama"),
        ("llama2", "llama"),
        ("llama", "llama"),
        ("mistral", "mistral"),
        ("mixtral", "mixtral"),
        ("deepseekcoder", "deepseek"),
        ("deepseek", "deepseek"),
        ("phi4", "phi"),
        ("phi3", "phi"),
        ("phi", "phi"),
        ("codellama", "codellama"),
        ("commandr", "command-r"),
    )
    for needle, fam in families:
        if compact.startswith(needle) or needle in compact:
            return fam
    token = re.split(r"[-_\d]", m, maxsplit=1)[0]
    return token or m


def same_model_family(a: str, b: str) -> bool:
    return model_family(a) == model_family(b)


def model_results_dir(results_root: Path, model: str) -> Path:
    return results_root / sanitize_model(model)


def profile_results_dir(results_root: Path, model: str, profile: str) -> Path:
    """Profile artifacts live beside the default suite's, never on top of them."""
    return model_results_dir(results_root, model) / sanitize_model(profile)
