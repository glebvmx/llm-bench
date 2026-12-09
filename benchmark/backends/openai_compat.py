"""OpenAI-compatible chat completions (vLLM, LM Studio, generic OpenAI API)."""

from __future__ import annotations

import time
from typing import Any

from benchmark.core.models import GenerationResult
from benchmark.utils.http import HttpError, http_json
from benchmark.utils.retry import with_retry

DEFAULT_URLS = {
    "openai": "http://127.0.0.1:8000/v1",
    "vllm": "http://127.0.0.1:8000/v1",
    "lmstudio": "http://127.0.0.1:1234/v1",
    "openrouter": "https://openrouter.ai/api/v1",
    "teamorouter": "https://api.teamorouter.com/v1",
}


class OpenAICompatBackend:
    def __init__(
        self,
        name: str = "openai",
        base_url: str | None = None,
        *,
        api_key: str | None = None,
        timeout: float | None = None,
        retries: int = 2,
        backoff_sec: float = 1.5,
        max_tokens: int | None = None,
        temperature: float | None = None,
        seed: int | None = None,
    ) -> None:
        self.name = name
        raw = (base_url or DEFAULT_URLS.get(name, DEFAULT_URLS["openai"])).rstrip("/")
        if not raw.startswith("http://") and not raw.startswith("https://"):
            raw = f"http://{raw}"
        self.base_url = raw
        self.api_key = api_key or "lm-studio"
        self.timeout = timeout
        self.retries = retries
        self.backoff_sec = backoff_sec
        self.max_tokens = max_tokens
        self.temperature = temperature
        self.seed = seed

    def healthcheck(self) -> bool:
        try:
            http_json(
                "GET",
                f"{self.base_url}/models",
                headers=self._headers(),
                timeout=5.0,
            )
            return True
        except HttpError:
            return False

    def _headers(self) -> dict[str, str]:
        return {"Authorization": f"Bearer {self.api_key}"}

    def generate(self, model: str, prompt: str) -> GenerationResult:
        payload: dict[str, Any] = {
            "model": model,
            "messages": [{"role": "user", "content": prompt}],
            "stream": False,
        }
        if self.max_tokens:
            payload["max_tokens"] = self.max_tokens
        if self.temperature is not None:
            payload["temperature"] = self.temperature
        if self.seed is not None:
            payload["seed"] = self.seed

        def _call() -> dict[str, Any]:
            return http_json(
                "POST",
                f"{self.base_url}/chat/completions",
                payload=payload,
                headers=self._headers(),
                timeout=self.timeout,
            )

        start = time.perf_counter()
        try:
            data = with_retry(
                _call,
                retries=self.retries,
                backoff_sec=self.backoff_sec,
                retry_on=(HttpError,),
            )
        except HttpError as exc:
            latency = time.perf_counter() - start
            return GenerationResult(
                text="",
                latency_sec=round(latency, 2),
                ok=False,
                error=str(exc),
            )
        latency = time.perf_counter() - start

        try:
            text = data["choices"][0]["message"]["content"] or ""
        except (KeyError, IndexError, TypeError):
            return GenerationResult(
                text="",
                latency_sec=round(latency, 2),
                ok=False,
                error="unexpected OpenAI-compatible response shape",
                raw=data,
            )

        usage = data.get("usage") or {}
        completion_tokens = usage.get("completion_tokens")
        tokens_per_sec = None
        if isinstance(completion_tokens, (int, float)) and latency > 0:
            tokens_per_sec = float(completion_tokens) / latency

        return GenerationResult(
            text=str(text),
            latency_sec=round(latency, 2),
            ok=True,
            prompt_eval_count=_as_int(usage.get("prompt_tokens")),
            eval_count=_as_int(completion_tokens),
            tokens_per_sec=(
                round(tokens_per_sec, 2) if tokens_per_sec is not None else None
            ),
            raw=data,
        )


def _as_int(value: Any) -> int | None:
    if value is None:
        return None
    try:
        return int(value)
    except (TypeError, ValueError):
        return None
