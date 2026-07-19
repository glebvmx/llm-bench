"""Subprocess helpers for validators."""

from __future__ import annotations

import os
import shutil
import subprocess
import time
from dataclasses import dataclass
from pathlib import Path


def have_cmd(name: str) -> bool:
    return shutil.which(name) is not None


@dataclass
class CmdResult:
    exit_code: int
    stdout: str
    stderr: str
    duration_sec: float
    timed_out: bool = False

    @property
    def combined(self) -> str:
        return (self.stdout or "") + (self.stderr or "")


def run_cmd(
    args: list[str],
    *,
    cwd: Path | None = None,
    timeout: float | None = 120.0,
    env: dict[str, str] | None = None,
) -> tuple[int, str]:
    """Backward-compatible: return (exit_code, stdout+stderr)."""
    r = run_cmd_detailed(args, cwd=cwd, timeout=timeout, env=env)
    return r.exit_code, r.combined


def run_cmd_detailed(
    args: list[str],
    *,
    cwd: Path | None = None,
    timeout: float | None = 120.0,
    env: dict[str, str] | None = None,
) -> CmdResult:
    run_env = os.environ.copy()
    if env:
        run_env.update(env)
    start = time.perf_counter()
    try:
        proc = subprocess.run(
            args,
            cwd=str(cwd) if cwd else None,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
            env=run_env,
        )
        duration = time.perf_counter() - start
        return CmdResult(
            exit_code=proc.returncode,
            stdout=proc.stdout or "",
            stderr=proc.stderr or "",
            duration_sec=round(duration, 3),
        )
    except FileNotFoundError:
        duration = time.perf_counter() - start
        return CmdResult(
            exit_code=127,
            stdout="",
            stderr=f"command not found: {args[0]}\n",
            duration_sec=round(duration, 3),
        )
    except subprocess.TimeoutExpired as exc:
        duration = time.perf_counter() - start
        out = ""
        err = f"timeout running: {' '.join(args)}\n"
        if exc.stdout:
            out = (
                exc.stdout
                if isinstance(exc.stdout, str)
                else exc.stdout.decode("utf-8", errors="replace")
            )
        if exc.stderr:
            err += (
                exc.stderr
                if isinstance(exc.stderr, str)
                else exc.stderr.decode("utf-8", errors="replace")
            )
        return CmdResult(
            exit_code=124,
            stdout=out,
            stderr=err,
            duration_sec=round(duration, 3),
            timed_out=True,
        )
