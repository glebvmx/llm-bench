"""Retry helper with exponential backoff."""

from __future__ import annotations

import time
from collections.abc import Callable
from typing import TypeVar

from benchmark.utils.logging import get_logger

T = TypeVar("T")
log = get_logger(__name__)


def with_retry(
    fn: Callable[[], T],
    *,
    retries: int,
    backoff_sec: float,
    retry_on: tuple[type[BaseException], ...] = (Exception,),
) -> T:
    last: BaseException | None = None
    attempts = max(1, retries + 1)
    for i in range(attempts):
        try:
            return fn()
        except retry_on as exc:  # type: ignore[misc]
            last = exc
            if i >= attempts - 1:
                break
            delay = backoff_sec * (2**i)
            log.warning(
                "retry %s/%s after error: %s (sleep %.1fs)", i + 1, attempts, exc, delay
            )
            time.sleep(delay)
    assert last is not None
    raise last
