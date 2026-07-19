"""Simple progress reporting."""

from __future__ import annotations

import sys
import threading


class Progress:
    def __init__(self, total: int) -> None:
        self.total = total
        self.current = 0
        self._lock = threading.Lock()

    def step(self, label: str) -> None:
        with self._lock:
            self.current += 1
            n = self.current
        print(f"[{n}/{self.total}] {label}", file=sys.stderr, flush=True)
