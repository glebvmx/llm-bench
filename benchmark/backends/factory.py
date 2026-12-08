"""Backend factory."""

from __future__ import annotations

from benchmark.backends.base import Backend
from benchmark.backends.ollama import OllamaBackend
from benchmark.backends.openai_compat import OpenAICompatBackend
from benchmark.core.config import Config

_OPENAI_COMPAT = frozenset({"openai", "vllm", "lmstudio", "openrouter", "teamorouter"})


def _make_backend(
    name: str,
    *,
    base_url: str | None,
    api_key: str | None,
    timeout: float | None,
    retries: int,
    backoff_sec: float,
    think: bool = False,
    max_tokens: int | None = None,
) -> Backend:
    key = (name or "ollama").lower().strip()
    common = dict(timeout=timeout, retries=retries, backoff_sec=backoff_sec)
    if key == "ollama":
        return OllamaBackend(base_url, think=think, **common)
    if key in _OPENAI_COMPAT:
        return OpenAICompatBackend(
            name=key,
            base_url=base_url,
            api_key=api_key,
            max_tokens=max_tokens,
            **common,
        )
    raise ValueError(f"Unknown backend: {name}")


def create_backend(config: Config) -> Backend:
    return _make_backend(
        config.backend or "ollama",
        base_url=config.backend_base_url,
        api_key=config.api_key,
        timeout=config.timeout_sec,
        retries=config.retries,
        backoff_sec=config.retry_backoff_sec,
        think=config.think,
    )


def create_judge_backend(config: Config) -> Backend | None:
    """Build a dedicated judge backend, or None to reuse the DUT backend."""
    if not config.judge_backend:
        return None
    return _make_backend(
        config.judge_backend,
        base_url=config.judge_base_url,
        api_key=config.resolve_judge_api_key(),
        timeout=config.timeout_sec,
        retries=config.retries,
        backoff_sec=config.retry_backoff_sec,
        think=False,
        max_tokens=config.judge_max_tokens,
    )
