"""Backend protocol."""

from __future__ import annotations

from typing import Protocol

from benchmark.core.models import GenerationResult


class Backend(Protocol):
    name: str

    def generate(self, model: str, prompt: str) -> GenerationResult:
        """Run a one-shot generation and return text + timing metrics."""

    def healthcheck(self) -> bool:
        """Return True if the backend is reachable."""
