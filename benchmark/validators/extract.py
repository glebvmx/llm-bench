"""Extract fenced markdown code blocks."""

from __future__ import annotations

import re

FENCE_RE = re.compile(
    r"```([^\n`]*)\r?\n(.*?)```",
    re.DOTALL,
)


def extract_fenced_blocks(text: str, languages: list[str] | None = None) -> list[str]:
    """Return code bodies for matching language fences.

    If ``languages`` is set, return only blocks whose info string matches any
    alias (case-insensitive exact or prefix). Do **not** fall back to unrelated
    fences — that caused false FAIL/PASS from bash/prose blocks.

    If there are no matching fences, return an empty list (caller may use
    ``blocks_or_whole`` for unfenced fallback).
    """
    blocks: list[tuple[str, str]] = []
    for m in FENCE_RE.finditer(text):
        lang = (m.group(1) or "").strip().lower().split()[0] if m.group(1) else ""
        body = m.group(2)
        # Normalize CRLF leftovers inside bodies
        body = body.replace("\r\n", "\n").replace("\r", "\n")
        blocks.append((lang, body))

    if not blocks:
        return []

    if languages:
        aliases = [a.lower() for a in languages]
        matched = [
            body
            for lang, body in blocks
            if any(lang == a or lang.startswith(a) for a in aliases)
        ]
        return matched

    return [body for _, body in blocks]


def blocks_or_whole(text: str, languages: list[str]) -> list[str]:
    """Prefer language-matched fences; else unfenced whole text if it looks like code."""
    found = extract_fenced_blocks(text, languages)
    if found:
        return found
    # No matching fences: only fall back to whole text when there are *no*
    # fences at all (avoid treating bash/prose fences as Go/YAML).
    if extract_fenced_blocks(text, languages=None):
        return []
    stripped = text.strip()
    return [stripped] if stripped else []
