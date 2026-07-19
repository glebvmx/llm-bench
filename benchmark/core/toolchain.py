"""Mandatory sandbox toolchain — all validator binaries must be present."""

from __future__ import annotations

from benchmark.validators.process import have_cmd

# (PATH binary, display name in error output)
REQUIRED_TOOLS: tuple[tuple[str, str], ...] = (
    ("go", "go"),
    ("terraform", "terraform"),
    ("kubectl", "kubectl"),
    ("kubeconform", "kubeconform"),
    ("ansible-playbook", "ansible"),
    ("ansible-lint", "ansible-lint"),
)


class ToolchainError(RuntimeError):
    """Sandbox is incomplete — required validator tool(s) missing."""


def missing_tools() -> list[str]:
    """Return display names of required tools not found on PATH."""
    return [display for binary, display in REQUIRED_TOOLS if not have_cmd(binary)]


def format_missing_tools(missing: list[str]) -> str:
    lines = ["Required tool not found:"]
    lines.extend(f"- {name}" for name in missing)
    return "\n".join(lines)


def require_toolchain() -> None:
    """Abort before any testing if the sandbox toolchain is incomplete."""
    missing = missing_tools()
    if missing:
        raise ToolchainError(format_missing_tools(missing))
