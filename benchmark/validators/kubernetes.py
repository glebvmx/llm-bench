"""Kubernetes validator: YAML parse + local schema + kubeconform -strict."""

from __future__ import annotations

import tempfile
from pathlib import Path
from typing import Any

from benchmark.core.models import ValidationResult
from benchmark.core.toolchain import ToolchainError, format_missing_tools
from benchmark.validators.extract import blocks_or_whole
from benchmark.validators.process import have_cmd, run_cmd

try:
    import yaml
except ImportError:  # pragma: no cover
    yaml = None  # type: ignore[assignment]

KUBECONFORM_CMD = [
    "kubeconform",
    "-strict",
    "-summary",
    "manifest.yaml",
]


def _load_docs(text: str) -> tuple[list[Any] | None, str]:
    """Parse multi-doc YAML. Returns (docs, error)."""
    if yaml is None:
        return None, "PyYAML not installed"
    try:
        docs = list(yaml.safe_load_all(text))
    except yaml.YAMLError as exc:
        return None, f"YAML parse error: {exc}"
    docs = [d for d in docs if d is not None]
    if not docs:
        return None, "empty YAML document"
    return docs, ""


def _require_map(doc: Any, path: str, lines: list[str]) -> dict[str, Any] | None:
    if not isinstance(doc, dict):
        lines.append(f"structure: {path} must be a mapping, got {type(doc).__name__}\n")
        return None
    return doc


def _check_doc(doc: Any, lines: list[str]) -> bool:
    """Strict local schema for common kinds. Unknown kinds require kubeconform."""
    d = _require_map(doc, "document", lines)
    if d is None:
        return False

    api = d.get("apiVersion")
    kind = d.get("kind")
    meta = d.get("metadata")
    ok = True

    if not isinstance(api, str) or not api.strip():
        lines.append("structure: missing/invalid apiVersion\n")
        ok = False
    if not isinstance(kind, str) or not kind.strip():
        lines.append("structure: missing/invalid kind\n")
        ok = False
    if not isinstance(meta, dict):
        lines.append("structure: missing/invalid metadata\n")
        ok = False
    else:
        name = meta.get("name")
        if not isinstance(name, str) or not name.strip():
            lines.append("structure: missing metadata.name\n")
            ok = False

    if not ok or not isinstance(kind, str):
        return False

    kind_l = kind.strip()
    if kind_l == "Deployment":
        return _check_deployment(d, lines) and ok
    if kind_l == "Service":
        return _check_service(d, lines) and ok
    if kind_l == "ConfigMap":
        return _check_configmap(d, lines) and ok
    if kind_l == "Pod":
        return _check_pod(d, lines) and ok
    if kind_l in {"Secret", "Namespace", "ServiceAccount"}:
        lines.append(f"structure: PASS (basic fields for {kind_l})\n")
        return True

    # Unknown / custom kinds: local check only verified top-level keys.
    # Do NOT PASS fabricated resources as fully validated — kubeconform decides.
    lines.append(
        f"structure: unknown kind {kind_l!r} — local check incomplete "
        "(needs kubeconform schema validation)\n"
    )
    return False


def _check_deployment(d: dict[str, Any], lines: list[str]) -> bool:
    spec = d.get("spec")
    if not isinstance(spec, dict):
        lines.append("structure: Deployment.spec missing\n")
        return False
    ok = True
    if "replicas" in spec and not isinstance(spec["replicas"], int):
        lines.append(
            f"structure: Deployment.spec.replicas must be int, "
            f"got {type(spec['replicas']).__name__}\n"
        )
        ok = False
    # Reject unknown top-level spec keys that look like hallucinations
    allowed_spec = {
        "replicas",
        "selector",
        "template",
        "strategy",
        "minReadySeconds",
        "revisionHistoryLimit",
        "paused",
        "progressDeadlineSeconds",
    }
    unknown = sorted(set(spec) - allowed_spec)
    if unknown:
        lines.append(f"structure: unknown Deployment.spec fields: {unknown}\n")
        ok = False

    sel = spec.get("selector")
    if not isinstance(sel, dict) or not isinstance(sel.get("matchLabels"), dict):
        lines.append("structure: Deployment.spec.selector.matchLabels required\n")
        ok = False

    tmpl = spec.get("template")
    if not isinstance(tmpl, dict):
        lines.append("structure: Deployment.spec.template required\n")
        return False
    tmeta = tmpl.get("metadata")
    if not isinstance(tmeta, dict) or not isinstance(tmeta.get("labels"), dict):
        lines.append("structure: Deployment.spec.template.metadata.labels required\n")
        ok = False
    tspec = tmpl.get("spec")
    if not isinstance(tspec, dict):
        lines.append("structure: Deployment.spec.template.spec required\n")
        return False
    containers = tspec.get("containers")
    if not isinstance(containers, list) or not containers:
        lines.append("structure: Deployment containers list required\n")
        return False
    for i, c in enumerate(containers):
        if not isinstance(c, dict):
            lines.append(f"structure: container[{i}] not a mapping\n")
            ok = False
            continue
        if not isinstance(c.get("name"), str) or not c["name"]:
            lines.append(f"structure: container[{i}].name required\n")
            ok = False
        if not isinstance(c.get("image"), str) or not c["image"]:
            lines.append(f"structure: container[{i}].image required\n")
            ok = False
    if ok:
        lines.append("structure: Deployment PASS\n")
    return ok


def _check_service(d: dict[str, Any], lines: list[str]) -> bool:
    spec = d.get("spec")
    if not isinstance(spec, dict):
        lines.append("structure: Service.spec missing\n")
        return False
    ok = True
    ports = spec.get("ports")
    if not isinstance(ports, list) or not ports:
        lines.append("structure: Service.spec.ports required\n")
        ok = False
    else:
        for i, p in enumerate(ports):
            if not isinstance(p, dict):
                lines.append(f"structure: ports[{i}] not a mapping\n")
                ok = False
                continue
            if "port" not in p or not isinstance(p["port"], int):
                lines.append(f"structure: ports[{i}].port must be int\n")
                ok = False
    if ok:
        lines.append("structure: Service PASS\n")
    return ok


def _check_configmap(d: dict[str, Any], lines: list[str]) -> bool:
    # data or binaryData may be absent; kind must be ConfigMap with valid meta
    lines.append("structure: ConfigMap PASS\n")
    return True


def _check_pod(d: dict[str, Any], lines: list[str]) -> bool:
    spec = d.get("spec")
    if not isinstance(spec, dict):
        lines.append("structure: Pod.spec missing\n")
        return False
    containers = spec.get("containers")
    if not isinstance(containers, list) or not containers:
        lines.append("structure: Pod.containers required\n")
        return False
    ok = True
    for i, c in enumerate(containers):
        if not isinstance(c, dict) or not c.get("name") or not c.get("image"):
            lines.append(f"structure: Pod.container[{i}] needs name+image\n")
            ok = False
    if ok:
        lines.append("structure: Pod PASS\n")
    return ok


class KubernetesValidator:
    name = "kubernetes"

    def validate(self, response: str) -> ValidationResult:
        if yaml is None:
            raise ToolchainError(
                "Required dependency not found:\n- PyYAML\n"
                "(install via requirements.txt / prepare the sandbox)"
            )
        if not have_cmd("kubeconform"):
            raise ToolchainError(format_missing_tools(["kubeconform"]))

        blocks = blocks_or_whole(response, ["yaml", "yml", "kubernetes"])
        if not blocks:
            return ValidationResult(status="FAIL", log="no Kubernetes YAML found\n")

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
        docs, err = _load_docs(code)
        if docs is None:
            lines.append(f"YAML: FAIL — {err}\n")
            return False, "".join(lines), warnings

        local_ok = True
        needs_schema = False
        for di, doc in enumerate(docs, start=1):
            lines.append(f"--- document {di}/{len(docs)} ---\n")
            before = len(lines)
            if not _check_doc(doc, lines):
                local_ok = False
                joined = "".join(lines[before:])
                if "unknown kind" in joined:
                    needs_schema = True

        # Hard local-schema failures (known kinds) fail before kubeconform.
        if not local_ok and not needs_schema:
            lines.append("local schema: FAIL\n")
            return False, "".join(lines), warnings

        with tempfile.TemporaryDirectory(prefix="llm-bench-k8s-") as tmp:
            work = Path(tmp)
            manifest = work / "manifest.yaml"
            manifest.write_text(
                code if code.endswith("\n") else code + "\n", encoding="utf-8"
            )

            lines.append("=== kubeconform -strict ===\n")
            rc, out = run_cmd(KUBECONFORM_CMD, cwd=work, timeout=60.0)
            lines.append(out)
            if rc != 0:
                lines.append("kubeconform: FAIL\n")
                return False, "".join(lines), warnings
            lines.append("kubeconform: PASS\n")
            return True, "".join(lines), warnings
