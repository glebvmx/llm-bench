"""Validator registry."""

from __future__ import annotations

from benchmark.core.models import ValidationResult
from benchmark.validators.ansible import AnsibleValidator
from benchmark.validators.go import GoValidator
from benchmark.validators.kubernetes import KubernetesValidator
from benchmark.validators.terraform import TerraformValidator


class NoneValidator:
    name = "none"

    def validate(self, response: str) -> ValidationResult:
        return ValidationResult(status="N/A", log="no artifact validator\n")


_REGISTRY = {
    "none": NoneValidator(),
    "go": GoValidator(),
    "terraform": TerraformValidator(),
    "kubernetes": KubernetesValidator(),
    "ansible": AnsibleValidator(),
}


def get_validator(name: str):
    key = (name or "none").strip().lower()
    if key not in _REGISTRY:
        return None
    return _REGISTRY[key]


def run_validator(name: str, response: str) -> ValidationResult:
    v = get_validator(name)
    if v is None:
        return ValidationResult(
            status="FAIL",
            log=f"Unknown validator: {name}\n",
            warnings=[f"unknown validator: {name}"],
        )
    return v.validate(response)
