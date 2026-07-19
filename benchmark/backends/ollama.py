"""Ollama HTTP API backend (`/api/generate`)."""

from __future__ import annotations

import time
from typing import Any

from benchmark.core.models import GenerationResult
from benchmark.utils.http import HttpError, http_json
from benchmark.utils.retry import with_retry


def _normalize_host(host: str | None) -> str:
    h = (host or "127.0.0.1:11434").strip()
    if h.startswith("http://") or h.startswith("https://"):
        return h.rstrip("/")
    return f"http://{h.rstrip('/')}"


class OllamaBackend:
    name = "ollama"

    def __init__(
        self,
        base_url: str | None = None,
        *,
        timeout: float | None = None,
        retries: int = 2,
        backoff_sec: float = 1.5,
        think: bool = False,
    ) -> None:
        self.base_url = _normalize_host(base_url)
        self.timeout = timeout
        self.retries = retries
        self.backoff_sec = backoff_sec
        self.think = think

    def healthcheck(self) -> bool:
        try:
            http_json("GET", f"{self.base_url}/api/version", timeout=5.0)
            return True
        except HttpError:
            return False

    def generate(self, model: str, prompt: str) -> GenerationResult:
        payload: dict[str, Any] = {
            "model": model,
            "prompt": prompt,
            "stream": False,
            "think": self.think,
        }

        def _call() -> dict[str, Any]:
            return http_json(
                "POST",
                f"{self.base_url}/api/generate",
                payload=payload,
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

        if "error" in data:
            return GenerationResult(
                text="",
                latency_sec=round(latency, 2),
                ok=False,
                error=str(data["error"]),
                raw=data,
            )

        text = str(data.get("response") or "")
        if not text and data.get("thinking"):
            text = str(data["thinking"])

        eval_count = data.get("eval_count")
        eval_duration = data.get("eval_duration")
        tokens_per_sec = None
        if (
            isinstance(eval_count, (int, float))
            and isinstance(eval_duration, (int, float))
            and eval_duration > 0
        ):
            tokens_per_sec = float(eval_count) / (float(eval_duration) / 1e9)

        return GenerationResult(
            text=text,
            latency_sec=round(latency, 2),
            ok=True,
            total_duration_ns=_as_int(data.get("total_duration")),
            load_duration_ns=_as_int(data.get("load_duration")),
            prompt_eval_count=_as_int(data.get("prompt_eval_count")),
            eval_count=_as_int(eval_count),
            eval_duration_ns=_as_int(eval_duration),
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
