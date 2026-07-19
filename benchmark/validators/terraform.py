"""Terraform validator: init → fmt → validate with plugin cache and diagnostics."""

from __future__ import annotations

import os
import re
import tempfile
import time
from pathlib import Path
from typing import Any

from benchmark.core.models import ValidationResult
from benchmark.core.toolchain import ToolchainError, format_missing_tools
from benchmark.validators.extract import blocks_or_whole
from benchmark.validators.process import CmdResult, have_cmd, run_cmd_detailed

# Default shared provider cache (override with TF_PLUGIN_CACHE_DIR).
DEFAULT_PLUGIN_CACHE = Path.home() / ".cache" / "llm-bench" / "tf-plugins"

INIT_TIMEOUT_SEC = 180.0
INIT_RETRIES = 3
INIT_RETRY_BACKOFF_SEC = 2.0

PROVIDER_RE = re.compile(
    r"""source\s*=\s*["']([^"']+)["']""",
    re.IGNORECASE,
)


def plugin_cache_dir() -> Path:
    raw = os.environ.get("TF_PLUGIN_CACHE_DIR", "").strip()
    path = Path(raw) if raw else DEFAULT_PLUGIN_CACHE
    path.mkdir(parents=True, exist_ok=True)
    return path


def extract_providers(code: str) -> list[str]:
    return list(dict.fromkeys(PROVIDER_RE.findall(code)))


def classify_init_error(
    output: str, *, timed_out: bool = False
) -> tuple[str, str, bool]:
    """Return (reason_code, human_reason, is_transient).

    Transient errors may be retried and, if exhausted, become semantic N/A.
    Non-transient errors are FAIL.
    """
    text = output or ""
    low = text.lower()

    if timed_out or "timeout running:" in low:
        return "timeout", "terraform init exceeded time limit", True

    # DNS / resolver
    if re.search(
        r"lookup .+: .+i/o timeout|no such host|Temporary failure in name resolution",
        text,
        re.I,
    ):
        m = re.search(
            r"lookup ([^\s:]+).*?(i/o timeout|no such host|[^\n]+)", text, re.I | re.S
        )
        detail = m.group(0).strip()[:200] if m else "DNS resolution failed"
        return "dns_resolve_failed", detail, True

    # TLS
    if re.search(r"TLS handshake|certificate|x509:", text, re.I):
        return "tls_handshake_failed", "TLS/certificate error talking to registry", True

    # Proxy
    if re.search(r"proxy|407 Proxy", text, re.I):
        return "proxy_error", "HTTP(S) proxy error while contacting registry", True

    # HTTP status
    if re.search(r"\b403\b|status code 403|Forbidden", text, re.I):
        return "http_403", "registry returned HTTP 403 Forbidden", False
    if re.search(r"\b404\b|status code 404|Not Found", text, re.I):
        return "http_404", "registry returned HTTP 404 Not Found", False

    # Permission / filesystem
    if re.search(r"permission denied|read-only file system", text, re.I):
        return "permission_denied", "permission denied writing providers/cache", False

    # Invalid provider source / not found (config problem, not network)
    if re.search(
        r"Invalid provider registry host|Invalid provider type|Could not retrieve the list of available versions|"
        r"provider registry\.[^ ]+ does not have a package|Failed to query provider packages|"
        r"does not have a provider named",
        text,
        re.I,
    ):
        # Distinguish network-flavored "Failed to query" from bad source
        if re.search(
            r"dial tcp|lookup |connection refused|i/o timeout|TLS handshake", text, re.I
        ):
            return (
                "registry_unreachable",
                "could not reach provider registry (network)",
                True,
            )
        return (
            "provider_not_found",
            "provider not found or invalid provider source",
            False,
        )

    if re.search(r"Failed to install provider", text, re.I):
        if re.search(
            r"dial tcp|lookup |connection refused|i/o timeout|Could not download|failed to retrieve",
            text,
            re.I,
        ):
            return (
                "provider_download_failed",
                "failed to download provider package (network)",
                True,
            )
        return "provider_install_failed", "failed to install provider", False

    if re.search(r"Failed to query available provider packages", text, re.I):
        if re.search(r"dial tcp|lookup |connection refused|i/o timeout", text, re.I):
            return (
                "registry_unreachable",
                "registry query failed due to network/DNS",
                True,
            )
        return (
            "registry_query_failed",
            "failed to query available provider packages",
            True,
        )

    if re.search(
        r"connection refused|network is unreachable|Connection reset", text, re.I
    ):
        return "registry_unreachable", "registry/network unreachable", True

    if re.search(
        r"Inconsistent dependency lock file|Missing required provider", text, re.I
    ):
        return "lockfile_error", "dependency lock file / required provider issue", False

    if re.search(r"Backend initialization|Error configuring the backend", text, re.I):
        return "backend_error", "backend initialization error", False

    if re.search(
        r"Invalid block|Unsupported block|Unsupported argument|Argument or block definition required",
        text,
        re.I,
    ):
        return "invalid_config", "invalid Terraform configuration syntax", False

    return "init_failed", "terraform init failed (see stderr)", False


def _format_step(
    *,
    name: str,
    status: str,
    exit_code: int | None = None,
    duration_sec: float | None = None,
    reason: str | None = None,
    reason_code: str | None = None,
    provider: list[str] | None = None,
    registry: str | None = None,
    cache_dir: str | None = None,
    attempt: int | None = None,
    attempts: int | None = None,
    stdout: str = "",
    stderr: str = "",
) -> str:
    lines = [f"### {name}", f"Status: {status}"]
    if exit_code is not None:
        lines.append(f"Exit code: {exit_code}")
    if duration_sec is not None:
        lines.append(f"Duration: {duration_sec:.3f}s")
    if attempt is not None and attempts is not None:
        lines.append(f"Attempt: {attempt}/{attempts}")
    if reason_code:
        lines.append(f"Reason code: {reason_code}")
    if reason:
        lines.append(f"Reason: {reason}")
    if provider:
        lines.append(f"Provider: {', '.join(provider)}")
    if registry:
        lines.append(f"Registry: {registry}")
    if cache_dir:
        lines.append(f"TF_PLUGIN_CACHE_DIR: {cache_dir}")
    lines.append("stdout:")
    lines.append(stdout.rstrip() if stdout.strip() else "(empty)")
    lines.append("stderr:")
    lines.append(stderr.rstrip() if stderr.strip() else "(empty)")
    lines.append("")
    return "\n".join(lines) + "\n"


class TerraformValidator:
    name = "terraform"

    def validate(self, response: str) -> ValidationResult:
        if not have_cmd("terraform"):
            raise ToolchainError(format_missing_tools(["terraform"]))

        blocks = blocks_or_whole(response, ["hcl", "terraform", "tf"])
        if not blocks:
            return ValidationResult(
                status="FAIL",
                log="## Terraform validation\n\nno Terraform code found\n",
                details={
                    "semantic_validation": "FAIL",
                    "reason": "no Terraform code found",
                },
            )

        cache = plugin_cache_dir()
        logs: list[str] = ["## Terraform validation\n"]
        warnings: list[str] = []
        details_blocks: list[dict[str, Any]] = []
        all_pass = True
        any_na = False

        for i, code in enumerate(blocks, start=1):
            logs.append(f"## Block {i}/{len(blocks)}\n")
            logs.append("```hcl\n" + code.rstrip() + "\n```\n\n")
            status, block_log, warns, detail = self._check_one(code, cache=cache)
            logs.append(block_log)
            warnings.extend(warns)
            details_blocks.append(detail)
            if status == "N/A":
                any_na = True
            elif status != "PASS":
                all_pass = False

        # Aggregate: any FAIL wins; else N/A if semantic validation unavailable; else PASS
        if not all_pass and not any_na:
            final = "FAIL"
        elif any_na and all_pass:
            final = "N/A"
            warnings.append(
                "Semantic validation N/A — terraform init could not complete "
                "(see Reason / stderr); do not treat as PASS"
            )
        elif any_na and not all_pass:
            final = "FAIL"
        else:
            final = "PASS"

        return ValidationResult(
            status=final,
            log="".join(logs),
            warnings=warnings,
            blocks_checked=len(blocks),
            details={
                "blocks": details_blocks,
                "plugin_cache": str(cache),
                "semantic_validation": final,
            },
        )

    def _tf_env(self, cache: Path) -> dict[str, str]:
        return {
            "TF_IN_AUTOMATION": "1",
            "TF_INPUT": "0",
            "TF_PLUGIN_CACHE_DIR": str(cache),
            # Avoid interactive prompts / color
            "CHECKPOINT_DISABLE": "1",
        }

    def _check_one(
        self, code: str, *, cache: Path
    ) -> tuple[str, str, list[str], dict[str, Any]]:
        warnings: list[str] = []
        providers = extract_providers(code)
        registry = "registry.terraform.io"
        detail: dict[str, Any] = {
            "providers": providers,
            "registry": registry,
            "plugin_cache": str(cache),
        }
        parts: list[str] = []

        with tempfile.TemporaryDirectory(prefix="llm-bench-tf-") as tmp:
            work = Path(tmp)
            main = work / "main.tf"
            main.write_text(
                code if code.endswith("\n") else code + "\n", encoding="utf-8"
            )
            env = self._tf_env(cache)

            # --- Init (with retries on transient network/DNS) ---
            init_status = "FAIL"
            init_reason = None
            init_code = None
            last: CmdResult | None = None
            for attempt in range(1, INIT_RETRIES + 1):
                last = run_cmd_detailed(
                    [
                        "terraform",
                        "init",
                        "-backend=false",
                        "-input=false",
                        "-no-color",
                    ],
                    cwd=work,
                    timeout=INIT_TIMEOUT_SEC,
                    env=env,
                )
                if last.exit_code == 0:
                    init_status = "PASS"
                    init_reason = None
                    init_code = None
                    parts.append(
                        _format_step(
                            name="Init",
                            status="PASS",
                            exit_code=0,
                            duration_sec=last.duration_sec,
                            provider=providers,
                            registry=registry,
                            cache_dir=str(cache),
                            attempt=attempt,
                            attempts=INIT_RETRIES,
                            stdout=last.stdout,
                            stderr=last.stderr,
                        )
                    )
                    break

                reason_code, reason, transient = classify_init_error(
                    last.combined, timed_out=last.timed_out
                )
                init_code = reason_code
                init_reason = reason
                if transient and attempt < INIT_RETRIES:
                    warnings.append(
                        f"terraform init attempt {attempt}/{INIT_RETRIES} "
                        f"transient ({reason_code}): {reason}"
                    )
                    time.sleep(INIT_RETRY_BACKOFF_SEC * (2 ** (attempt - 1)))
                    continue

                # Final failure for this init
                if transient:
                    init_status = "N/A"
                    warnings.append(
                        f"Semantic validation N/A — {reason_code}: {reason}"
                    )
                else:
                    init_status = "FAIL"
                parts.append(
                    _format_step(
                        name="Init",
                        status=init_status,
                        exit_code=last.exit_code,
                        duration_sec=last.duration_sec,
                        reason=reason,
                        reason_code=reason_code,
                        provider=providers,
                        registry=registry,
                        cache_dir=str(cache),
                        attempt=attempt,
                        attempts=INIT_RETRIES,
                        stdout=last.stdout,
                        stderr=last.stderr,
                    )
                )
                break

            detail["init"] = {
                "status": init_status,
                "reason_code": init_code,
                "reason": init_reason,
                "exit_code": last.exit_code if last else None,
                "duration_sec": last.duration_sec if last else None,
            }

            if init_status != "PASS":
                # Cannot run semantic validate; mark Fmt/Validate as skipped
                parts.append(
                    _format_step(
                        name="Fmt",
                        status="N/A",
                        reason="skipped because init did not succeed",
                    )
                )
                parts.append(
                    _format_step(
                        name="Validate",
                        status="N/A",
                        reason="skipped because init did not succeed — semantic validation unavailable",
                        reason_code=init_code,
                    )
                )
                detail["fmt"] = {"status": "N/A"}
                detail["validate"] = {"status": "N/A"}
                detail["semantic_validation"] = (
                    "N/A" if init_status == "N/A" else "FAIL"
                )
                return init_status, "".join(parts), warnings, detail

            # --- Fmt (after successful init; style-only WARN, not FAIL) ---
            fmt = run_cmd_detailed(
                ["terraform", "fmt", "-check", "-no-color", "main.tf"],
                cwd=work,
                timeout=60.0,
                env=env,
            )
            if fmt.exit_code == 0:
                fmt_status = "PASS"
                parts.append(
                    _format_step(
                        name="Fmt",
                        status="PASS",
                        exit_code=0,
                        duration_sec=fmt.duration_sec,
                        stdout=fmt.stdout,
                        stderr=fmt.stderr,
                    )
                )
            else:
                # Auto-fix for subsequent validate readability; still WARN
                run_cmd_detailed(
                    ["terraform", "fmt", "-no-color", "main.tf"],
                    cwd=work,
                    timeout=60.0,
                    env=env,
                )
                fmt_status = "WARN"
                warnings.append("terraform fmt style issues (non-fatal)")
                parts.append(
                    _format_step(
                        name="Fmt",
                        status="WARN",
                        exit_code=fmt.exit_code,
                        duration_sec=fmt.duration_sec,
                        reason="style only — auto-fixed for validate; not a semantic FAIL",
                        stdout=fmt.stdout,
                        stderr=fmt.stderr,
                    )
                )
            detail["fmt"] = {"status": fmt_status, "exit_code": fmt.exit_code}

            # --- Validate ---
            val = run_cmd_detailed(
                ["terraform", "validate", "-no-color"],
                cwd=work,
                timeout=120.0,
                env=env,
            )
            if val.exit_code == 0:
                parts.append(
                    _format_step(
                        name="Validate",
                        status="PASS",
                        exit_code=0,
                        duration_sec=val.duration_sec,
                        stdout=val.stdout,
                        stderr=val.stderr,
                    )
                )
                detail["validate"] = {"status": "PASS", "exit_code": 0}
                detail["semantic_validation"] = "PASS"
                return "PASS", "".join(parts), warnings, detail

            # Classify validate failures (usually config errors)
            v_code, v_reason, _ = classify_init_error(val.combined)
            if v_code == "init_failed":
                v_code, v_reason = (
                    "validate_failed",
                    "terraform validate failed (see stderr)",
                )
            parts.append(
                _format_step(
                    name="Validate",
                    status="FAIL",
                    exit_code=val.exit_code,
                    duration_sec=val.duration_sec,
                    reason=v_reason,
                    reason_code=v_code,
                    stdout=val.stdout,
                    stderr=val.stderr,
                )
            )
            detail["validate"] = {
                "status": "FAIL",
                "exit_code": val.exit_code,
                "reason_code": v_code,
                "reason": v_reason,
            }
            detail["semantic_validation"] = "FAIL"
            return "FAIL", "".join(parts), warnings, detail
