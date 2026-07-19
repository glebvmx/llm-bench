"""Ansible validator: ansible-playbook --syntax-check + ansible-lint."""

from __future__ import annotations

import tempfile
from pathlib import Path

from benchmark.core.models import ValidationResult
from benchmark.core.toolchain import ToolchainError, format_missing_tools
from benchmark.validators.extract import blocks_or_whole
from benchmark.validators.process import have_cmd, run_cmd


class AnsibleValidator:
    name = "ansible"

    def validate(self, response: str) -> ValidationResult:
        missing: list[str] = []
        if not have_cmd("ansible-playbook"):
            missing.append("ansible")
        if not have_cmd("ansible-lint"):
            missing.append("ansible-lint")
        if missing:
            raise ToolchainError(format_missing_tools(missing))

        blocks = blocks_or_whole(response, ["yaml", "yml", "ansible"])
        if not blocks:
            return ValidationResult(status="FAIL", log="no Ansible playbook found\n")

        logs: list[str] = []
        warnings: list[str] = []
        all_pass = True
        for i, code in enumerate(blocks, start=1):
            logs.append(f"=== block {i}/{len(blocks)} ===\n{code}\n")
            ok, block_log, warns = self._check_one(code)
            logs.append(block_log)
            warnings.extend(warns)
            if not ok:
                all_pass = False

        return ValidationResult(
            status="PASS" if all_pass else "FAIL",
            log="".join(logs),
            warnings=warnings,
            blocks_checked=len(blocks),
        )

    def _check_one(self, code: str) -> tuple[bool, str, list[str]]:
        lines: list[str] = []
        warnings: list[str] = []
        with tempfile.TemporaryDirectory(prefix="llm-bench-ansible-") as tmp:
            work = Path(tmp)
            playbook = work / "playbook.yml"
            inventory = work / "inventory.ini"
            playbook.write_text(
                code if code.endswith("\n") else code + "\n", encoding="utf-8"
            )
            inventory.write_text(
                "localhost ansible_connection=local\n", encoding="utf-8"
            )
            # Skip style-only rules models aren't prompted for; keep substantive checks.
            (work / ".ansible-lint").write_text(
                "skip_list:\n"
                "  - name[play]\n"
                "  - name[missing]\n"
                "  - fqcn[action-core]\n"
                "  - fqcn[action]\n"
                "  - yaml[line-length]\n"
                "  - yaml[truthy]\n",
                encoding="utf-8",
            )

            lines.append("=== ansible-playbook --syntax-check ===\n")
            rc, out = run_cmd(
                [
                    "ansible-playbook",
                    "--syntax-check",
                    "-i",
                    "inventory.ini",
                    "playbook.yml",
                ],
                cwd=work,
            )
            lines.append(out)
            if rc != 0:
                lines.append("ansible syntax-check: FAIL\n")
                return False, "".join(lines), warnings
            lines.append("ansible syntax-check: PASS\n")

            lines.append("=== ansible-lint ===\n")
            rc, out = run_cmd(
                ["ansible-lint", "-q", "playbook.yml"],
                cwd=work,
                timeout=60.0,
            )
            lines.append(out)
            if rc != 0:
                lines.append("ansible-lint: FAIL\n")
                return False, "".join(lines), warnings
            lines.append("ansible-lint: PASS\n")

            return True, "".join(lines), warnings
