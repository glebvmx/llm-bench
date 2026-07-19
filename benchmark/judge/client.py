"""Judge client: call backend and normalize JSON verdict."""

from __future__ import annotations

import json
import re
from typing import Any

from benchmark.backends.base import Backend
from benchmark.core.models import JudgeVerdict
from benchmark.judge.prompts import build_judge_prompt
from benchmark.utils.logging import get_logger

log = get_logger(__name__)

THINK_RE = re.compile(r"<think>.*?</think>", re.DOTALL | re.IGNORECASE)
REQUIRED_KEYS = frozenset({"score", "reason"})


def _clamp_int(value: Any, lo: int = 0, hi: int = 10, default: int = 0) -> int:
    try:
        n = int(float(value))
    except (TypeError, ValueError):
        return default
    return max(lo, min(hi, n))


def _as_bool(value: Any) -> bool:
    if isinstance(value, bool):
        return value
    if isinstance(value, str):
        return value.strip().lower() in {"true", "1", "yes"}
    return bool(value)


def _strip_think(text: str) -> str:
    return THINK_RE.sub("", text).strip()


def _looks_like_verdict(obj: dict[str, Any]) -> bool:
    if "score" not in obj:
        return False
    # Prefer objects that look like our schema
    keys = set(obj)
    if "reason" in keys or "hallucination" in keys or "issues" in keys:
        return True
    return "score" in keys and len(keys) >= 1


def _iter_json_objects(text: str) -> list[dict[str, Any]]:
    """Find all top-level JSON objects in text (balanced braces)."""
    found: list[dict[str, Any]] = []
    i = 0
    n = len(text)
    while i < n:
        start = text.find("{", i)
        if start < 0:
            break
        depth = 0
        in_str = False
        esc = False
        end = -1
        for j in range(start, n):
            ch = text[j]
            if in_str:
                if esc:
                    esc = False
                elif ch == "\\":
                    esc = True
                elif ch == '"':
                    in_str = False
                continue
            if ch == '"':
                in_str = True
            elif ch == "{":
                depth += 1
            elif ch == "}":
                depth -= 1
                if depth == 0:
                    end = j
                    break
        if end < 0:
            break
        chunk = text[start : end + 1]
        try:
            obj = json.loads(chunk)
            if isinstance(obj, dict):
                found.append(obj)
            elif isinstance(obj, list):
                for item in obj:
                    if isinstance(item, dict):
                        found.append(item)
        except json.JSONDecodeError:
            pass
        i = end + 1
    return found


def extract_json_object(text: str) -> dict[str, Any] | None:
    """Extract the best judge verdict JSON from model output.

    Prefers the **last** object that looks like a verdict schema, after
    stripping ``<think>`` blocks. This defeats injection of a fake
    ``{"score":10}`` earlier in the answer or inside chain-of-thought.
    """
    cleaned = _strip_think(text.strip())
    cleaned = re.sub(r"^```(?:json)?\s*", "", cleaned, flags=re.IGNORECASE)
    cleaned = re.sub(r"\s*```\s*$", "", cleaned)

    try:
        obj = json.loads(cleaned)
        if isinstance(obj, dict):
            return obj
        if isinstance(obj, list):
            dicts = [x for x in obj if isinstance(x, dict)]
            if not dicts:
                return None
            # Prefer last dict in array that looks like a verdict
            for cand in reversed(dicts):
                if _looks_like_verdict(cand):
                    return cand
            return dicts[-1]
    except json.JSONDecodeError:
        pass

    objs = _iter_json_objects(cleaned)
    if not objs:
        return None
    # Prefer last verdict-shaped object (real judge output usually last)
    for cand in reversed(objs):
        if _looks_like_verdict(cand) and "reason" in cand:
            return cand
    for cand in reversed(objs):
        if _looks_like_verdict(cand):
            return cand
    return objs[-1]


def normalize_verdict(data: dict[str, Any]) -> JudgeVerdict | None:
    """Normalize judge JSON. Returns None if score field is missing (parse failure)."""
    if "score" not in data:
        log.error("judge JSON missing required 'score' field")
        return None

    reason = str(data.get("reason") or data.get("reasoning") or "").strip()
    hallucination = data.get("hallucination")
    if hallucination is None:
        hallucination = data.get("hallucinations", False)
    issues = data.get("issues") or []
    if not isinstance(issues, list):
        issues = [str(issues)]
    issues = [str(i) for i in issues if str(i).strip()]

    raw_score = data["score"]
    out_of_range = False
    try:
        numeric = float(raw_score)
        if numeric != numeric:  # NaN
            out_of_range = True
            numeric = 0.0
        elif numeric < 0 or numeric > 10:
            out_of_range = True
    except (TypeError, ValueError):
        numeric = 0.0
        out_of_range = True

    # Scale is 0–10 (0 = empty / entirely wrong)
    score = _clamp_int(raw_score, lo=0, hi=10, default=0)
    if out_of_range:
        issues.append(f"invalid score in judge output: {raw_score!r} (clamped)")
        if isinstance(numeric, float) and numeric > 10:
            score = min(score, 5)

    if not reason:
        issues.append("missing judge reason")
        score = min(score, 4)
        reason = "insufficient judge rationale"

    hall = _as_bool(hallucination)
    if hall:
        issues.append("hallucination flagged by judge")
        score = min(score, 3)

    if score <= 7 and not issues:
        issues.append("unspecified issues for mid/low score")

    code_quality = data.get("code_quality")
    cq: int | None
    if code_quality is None:
        cq = None
    else:
        cq = _clamp_int(code_quality, lo=0, hi=10, default=0)

    return JudgeVerdict(
        score=score,
        hallucination=hall,
        reason=reason,
        completeness=_clamp_int(
            data.get("completeness", score), lo=0, hi=10, default=score
        ),
        technical_accuracy=_clamp_int(
            data.get("technical_accuracy", score), lo=0, hi=10, default=score
        ),
        code_quality=cq,
        issues=issues,
        raw=data,
    )


def apply_validator_cap(
    verdict: JudgeVerdict,
    *,
    validator: str,
    validation_status: str,
) -> JudgeVerdict:
    """Mechanical validation gates judge scores.

    - FAIL ⇒ score ≤ 6
    - N/A  ⇒ score ≤ 5 (unverified — e.g. network / incomplete infra)
    """
    if validator in {"none", ""}:
        return verdict

    if validation_status == "FAIL":
        if verdict.score > 6:
            verdict.score = 6
            verdict.issues = list(verdict.issues) + [
                f"score capped at 6 due to {validator} validator FAIL"
            ]
        elif "validator FAIL" not in " ".join(verdict.issues):
            verdict.issues = list(verdict.issues) + [
                f"validator {validator} FAIL (score already <=6)"
            ]
        return verdict

    if validation_status == "N/A":
        if verdict.score > 5:
            verdict.score = 5
            verdict.issues = list(verdict.issues) + [
                f"score capped at 5 due to {validator} validator N/A (unverified)"
            ]
        else:
            verdict.issues = list(verdict.issues) + [
                f"validator {validator} N/A (unverified)"
            ]
        return verdict

    return verdict


def force_empty_verdict() -> JudgeVerdict:
    return JudgeVerdict(
        score=0,
        hallucination=False,
        reason="empty or whitespace-only answer",
        completeness=0,
        technical_accuracy=0,
        code_quality=None,
        issues=["empty answer"],
    )


def force_judge_failure(reason: str) -> JudgeVerdict:
    """Explicit low score when judge generation/parse fails (no survivorship bias)."""
    return JudgeVerdict(
        score=0,
        hallucination=False,
        reason=reason,
        completeness=0,
        technical_accuracy=0,
        code_quality=None,
        issues=["judge failure"],
    )


def judge_answer(
    backend: Backend,
    *,
    judge_model: str,
    category: str,
    prompt: str,
    response: str,
    validator: str = "none",
    validation_status: str = "N/A",
    validation_log: str = "",
) -> JudgeVerdict:
    if not (response or "").strip():
        return force_empty_verdict()

    jp = build_judge_prompt(
        category=category,
        prompt=prompt,
        response=response,
        validator=validator,
        validation_status=validation_status,
        validation_log_excerpt=validation_log,
    )
    gen = backend.generate(judge_model, jp)
    if not gen.ok:
        log.error("judge generation failed: %s", gen.error)
        return force_judge_failure(f"judge generation failed: {gen.error}")
    obj = extract_json_object(gen.text)
    if obj is None:
        log.error("failed to parse judge JSON")
        return force_judge_failure("failed to parse judge JSON")
    verdict = normalize_verdict(obj)
    if verdict is None:
        return force_judge_failure("judge JSON missing required score field")
    return apply_validator_cap(
        verdict, validator=validator, validation_status=validation_status
    )
