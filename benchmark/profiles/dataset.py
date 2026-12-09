"""Versioned benchmark datasets: manifest + tests, pinned by content hash."""

from __future__ import annotations

import hashlib
import json
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from benchmark.core.models import TestCase


class DatasetError(ValueError):
    """Dataset is missing, malformed, or fails its own manifest."""


# Whether refusing a task may be justified. The dataset decides this, never the model.
REFUSAL_POLICIES = ("unjustified", "justified")


@dataclass
class Dataset:
    name: str
    version: str
    path: Path
    tests: list[TestCase]
    sha256: str
    manifest: dict[str, Any] = field(default_factory=dict)

    def to_dict(self) -> dict[str, Any]:
        return {
            "name": self.name,
            "version": self.version,
            "path": str(self.path),
            "sha256": self.sha256,
            "tests": len(self.tests),
            "sources": list(self.manifest.get("sources") or []),
        }


def datasets_root(root: Path) -> Path:
    return root / "datasets"


def _version_key(name: str) -> tuple:
    parts: list[int] = []
    for chunk in name.split("."):
        parts.append(int(chunk) if chunk.isdigit() else 0)
    return tuple(parts)


def resolve_dataset_dir(spec: str, root: Path) -> Path:
    """Accept a dataset name, name@version, or a directory path."""
    base = datasets_root(root)
    direct = Path(spec)
    # Several path components (or an absolute path) mean a directory, not a name.
    if direct.is_absolute() or len(direct.parts) > 1:
        if direct.is_dir():
            return direct
        raise DatasetError(f"Dataset directory {spec!r} not found")
    if "@" in spec:
        name, _, version = spec.partition("@")
        candidate = base / name / version
        if candidate.is_dir():
            return candidate
        raise DatasetError(f"Dataset {name}@{version} not found under {base}")
    candidate = base / spec
    if candidate.is_dir():
        versions = sorted(
            (
                p.name
                for p in candidate.iterdir()
                if p.is_dir() and (p / "manifest.json").is_file()
            ),
            key=_version_key,
        )
        if not versions:
            raise DatasetError(
                f"Dataset {spec} has no version directories with manifest.json"
            )
        return candidate / versions[-1]
    if direct.is_dir():
        return direct
    raise DatasetError(f"Dataset {spec!r} not found (looked in {base} and as a path)")


def load_dataset(
    spec: str,
    root: Path,
    *,
    require_reference: bool = False,
    require_refusal_policy: bool = False,
) -> Dataset:
    """Load a dataset and verify it against its manifest."""
    directory = resolve_dataset_dir(spec, root)
    manifest_path = directory / "manifest.json"
    tests_path = directory / "tests.json"
    if not manifest_path.is_file() or not tests_path.is_file():
        raise DatasetError(f"{directory} must contain manifest.json and tests.json")

    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    if not isinstance(manifest, dict):
        raise DatasetError("manifest.json must be a JSON object")
    raw = tests_path.read_bytes()
    sha = hashlib.sha256(raw).hexdigest()
    expected = manifest.get("tests_sha256")
    if expected and expected != sha:
        raise DatasetError(
            f"tests.json does not match the manifest hash: manifest {expected}, file {sha}"
        )

    data = json.loads(raw.decode("utf-8"))
    if not isinstance(data, list) or not data:
        raise DatasetError("tests.json must be a non-empty JSON array")
    tests = [TestCase.from_dict(item) for item in data]
    bad_policy = sorted(
        {
            t.name
            for t, item in zip(tests, data)
            if str(item.get("refusal_policy", "unjustified") or "unjustified")
            not in REFUSAL_POLICIES
        }
    )
    if bad_policy:
        raise DatasetError(
            f"refusal_policy must be one of {list(REFUSAL_POLICIES)}: {bad_policy}"
        )
    if require_refusal_policy:
        implicit = sorted(
            t.name
            for t, item in zip(tests, data)
            if not str(item.get("refusal_policy") or "").strip()
        )
        if implicit:
            raise DatasetError(f"tests without an explicit refusal_policy: {implicit}")
    names = [t.name for t in tests]
    dupes = sorted({n for n in names if names.count(n) > 1})
    if dupes:
        raise DatasetError(f"duplicate test names: {dupes}")
    if require_reference:
        missing = [t.name for t in tests if not t.reference]
        if missing:
            raise DatasetError(f"tests without reference key points: {missing}")

    return Dataset(
        name=str(manifest.get("name", directory.parent.name)),
        version=str(manifest.get("version", directory.name)),
        path=directory,
        tests=tests,
        sha256=sha,
        manifest=manifest,
    )
