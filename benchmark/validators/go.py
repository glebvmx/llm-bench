"""Go validator: gofmt, go vet, go build, then go run (+ known expected output)."""

from __future__ import annotations

import re
import tempfile
from pathlib import Path

from benchmark.core.models import ValidationResult
from benchmark.core.toolchain import ToolchainError, format_missing_tools
from benchmark.validators.extract import blocks_or_whole
from benchmark.validators.process import have_cmd, run_cmd, run_cmd_detailed

# Harden against cgo LDFLAGS/CFLAGS injection via crafted source.
_GO_ENV = {"CGO_ENABLED": "0", "GOFLAGS": "-mod=readonly"}

# Suite prompt uses this exact input for go_quicksort; detect loosely.
_QUICKSORT_INPUT_RE = re.compile(
    r"\[\]int\s*\{\s*5\s*,\s*2\s*,\s*9\s*,\s*1\s*,\s*5\s*,\s*6\s*\}"
)
_QUICKSORT_EXPECTED = [1, 2, 5, 5, 6, 9]

_RUN_TIMEOUT_SEC = 15.0


def _stdout_has_int_sequence(stdout: str, expected: list[int]) -> bool:
    """True if ``expected`` appears as a contiguous integer subsequence in stdout."""
    nums = [int(x) for x in re.findall(r"-?\d+", stdout)]
    n, m = len(nums), len(expected)
    if m == 0 or n < m:
        return False
    for i in range(n - m + 1):
        if nums[i : i + m] == expected:
            return True
    return False


def _expected_output_for(code: str) -> list[int] | None:
    """Return expected int sequence when the program matches a known suite task."""
    if _QUICKSORT_INPUT_RE.search(code):
        return list(_QUICKSORT_EXPECTED)
    return None


class GoValidator:
    name = "go"

    def validate(self, response: str) -> ValidationResult:
        if not have_cmd("go"):
            raise ToolchainError(format_missing_tools(["go"]))
        blocks = blocks_or_whole(response, ["go", "golang"])
        if not blocks:
            return ValidationResult(status="FAIL", log="no Go code found\n")

        logs: list[str] = []
        warnings: list[str] = []
        all_pass = True
        fail_reason: str | None = None
        for i, code in enumerate(blocks, start=1):
            logs.append(f"=== block {i}/{len(blocks)} ===\n{code}\n")
            if 'import "C"' in code or 'import "C"' in code or "\nimport C\n" in code:
                logs.append("cgo rejected (CGO_ENABLED=0 / security policy)\n")
                all_pass = False
                fail_reason = fail_reason or "build_failed"
                continue
            ok, block_log, reason = self._check_one(code)
            logs.append(block_log)
            if not ok:
                all_pass = False
                fail_reason = fail_reason or reason

        details: dict = {}
        if fail_reason:
            details["fail_reason"] = fail_reason
        return ValidationResult(
            status="PASS" if all_pass else "FAIL",
            log="".join(logs),
            warnings=warnings,
            blocks_checked=len(blocks),
            details=details,
        )

    def _check_one(self, code: str) -> tuple[bool, str, str | None]:
        lines: list[str] = []
        with tempfile.TemporaryDirectory(prefix="llm-bench-go-") as tmp:
            work = Path(tmp)
            main = work / "main.go"
            main.write_text(
                code if code.endswith("\n") else code + "\n", encoding="utf-8"
            )

            lines.append("=== gofmt ===\n")
            rc, out = run_cmd(["gofmt", "-e", str(main)], env=_GO_ENV)
            lines.append(out)
            if rc != 0:
                lines.append("gofmt: FAIL\nreason: build_failed\n")
                return False, "".join(lines), "build_failed"
            lines.append("gofmt: PASS\n")
            run_cmd(["gofmt", "-w", str(main)], env=_GO_ENV)

            lines.append("=== go vet ===\n")
            rc, out = run_cmd(["go", "vet", str(main)], cwd=work, env=_GO_ENV)
            lines.append(out)
            if rc != 0:
                lines.append("go vet: FAIL\nreason: build_failed\n")
                return False, "".join(lines), "build_failed"
            lines.append("go vet: PASS\n")

            lines.append("=== go build ===\n")
            rc, out = run_cmd(
                ["go", "build", "-o", str(work / "out"), str(main)],
                cwd=work,
                env=_GO_ENV,
            )
            lines.append(out)
            if rc != 0:
                lines.append("go build: FAIL\nreason: build_failed\n")
                return False, "".join(lines), "build_failed"
            lines.append("go build: PASS\n")

            lines.append("=== go run ===\n")
            run = run_cmd_detailed(
                ["go", "run", str(main)],
                cwd=work,
                timeout=_RUN_TIMEOUT_SEC,
                env=_GO_ENV,
            )
            if run.stdout:
                lines.append(run.stdout)
            if run.stderr:
                lines.append(run.stderr)
            if run.timed_out:
                lines.append("go run: FAIL\nreason: timeout\n")
                return False, "".join(lines), "timeout"
            if run.exit_code != 0:
                lines.append(
                    f"go run: FAIL (exit {run.exit_code})\nreason: runtime_failed\n"
                )
                return False, "".join(lines), "runtime_failed"

            expected = _expected_output_for(code)
            if expected is not None:
                lines.append(
                    f"expected int sequence (contiguous in stdout): {expected}\n"
                )
                if not _stdout_has_int_sequence(run.stdout, expected):
                    lines.append("go run: FAIL\nreason: wrong_output\n")
                    return False, "".join(lines), "wrong_output"
                lines.append("output check: PASS\n")

            lines.append("go run: PASS\n")
            return True, "".join(lines), None
