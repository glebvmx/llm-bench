"""Validator protocol."""

from __future__ import annotations

from typing import Protocol

from benchmark.core.models import ValidationResult


class Validator(Protocol):
    name: str

    def validate(self, response: str) -> ValidationResult: ...
