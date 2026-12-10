"""Benchmark suite runner."""

from __future__ import annotations

import json
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime
from pathlib import Path
from tempfile import mkdtemp
from typing import Any

from benchmark import __version__
from benchmark.backends.base import Backend
from benchmark.backends.factory import create_backend, create_judge_backend
from benchmark.core.config import (
    Config,
    model_family,
    model_results_dir,
    profile_results_dir,
    same_model_family,
    sanitize_test_name,
)
from benchmark.core.models import (
    BenchmarkResult,
    JudgeVerdict,
    TestCase,
    TestResult,
)
from benchmark.core.scoring import ARTIFACT_VALIDATORS, build_benchmark_result
from benchmark.core.toolchain import require_toolchain
from benchmark.judge.client import judge_answer
from benchmark.profiles import defensive_security as defensive
from benchmark.profiles.dataset import Dataset
from benchmark.storage.file_store import FileRunStore
from benchmark.utils.logging import get_logger
from benchmark.utils.progress import Progress
from benchmark.validators.registry import run_validator

log = get_logger(__name__)

# Judge score below this → Result FAIL (knowledge tests only)
JUDGE_PASS_THRESHOLD = 5

# Validators that leave the verdict to the judge
KNOWLEDGE_VALIDATORS = frozenset({"none", ""})

# Warnings that describe one particular verdict, not the answer
_JUDGE_WARNINGS = frozenset({"hallucination detected", "judge failure — scored as 0"})


def load_tests(path: Path) -> list[TestCase]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, list):
        raise ValueError("tests.json must be a JSON array")
    return [TestCase.from_dict(item) for item in data]


def _decide_result(
    *,
    generation_ok: bool,
    validator: str,
    compile_status: str,
    validate_status: str,
    judge_score: int | None,
    no_judge: bool,
) -> str:
    """Objective-first verdict.

    Artifact validators (go/terraform/kubernetes): the real tool is the
    single source of truth — result mirrors the validation status (PASS/FAIL/N/A),
    judge never participates. N/A is only for transient infrastructure limits
    (e.g. terraform registry unreachable), never for a missing toolchain binary.

    Knowledge tests (validator none): judge decides (threshold 5); without a
    judge in full mode the test cannot claim PASS.
    """
    if not generation_ok:
        return "FAIL"

    if validator in ARTIFACT_VALIDATORS:
        status = compile_status if validator == "go" else validate_status
        return status if status in {"PASS", "FAIL", "N/A"} else "FAIL"

    # Knowledge tests without a judge cannot claim PASS
    if not no_judge and judge_score is None:
        return "FAIL"
    if judge_score is not None and judge_score < JUDGE_PASS_THRESHOLD:
        return "FAIL"
    return "PASS"


def _status_warnings(
    validator: str, compile_status: str, validate_status: str
) -> list[str]:
    out: list[str] = []
    if compile_status == "FAIL":
        out.append("compile failed")
    if validator == "terraform":
        if validate_status == "FAIL":
            out.append("invalid terraform")
        elif validate_status == "N/A":
            out.append("terraform semantic validation N/A (see validate.log Reason)")
    if validator == "kubernetes" and validate_status == "FAIL":
        out.append("invalid kubernetes")
    return out


def _assert_judge_policy(model: str, judge_model: str | None, config: Config) -> None:
    if config.no_judge or not judge_model:
        return
    if model.strip() == judge_model.strip():
        raise RuntimeError(
            f"Judge model must differ from tested model ({model!r}). "
            "Pass a cross-family --judge, or --no-judge / "
            "LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE=1 (not recommended)."
        )
    if same_model_family(model, judge_model) and not config.allow_same_family_judge:
        raise RuntimeError(
            f"Same-family judge blocked: tested={model!r} judge={judge_model!r} "
            f"(family match). Use a cross-family judge, or set "
            "LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE=1 to override."
        )


def _judge_answer(
    case: TestCase,
    response: str,
    *,
    judge_be: Backend,
    judge_model: str,
) -> tuple[JudgeVerdict, list[str]]:
    """Judge one answer and return the verdict with its warnings."""
    judge = judge_answer(
        judge_be,
        judge_model=judge_model,
        category=case.category,
        prompt=case.prompt,
        response=response,
        validator=case.validator,
        validation_status="N/A",
        validation_log="",
    )
    warnings: list[str] = []
    if judge.hallucination:
        warnings.append("hallucination detected")
    if "judge failure" in judge.issues:
        warnings.append("judge failure — scored as 0")
    return judge, warnings


def run_single_test(
    case: TestCase,
    *,
    model: str,
    backend: Backend,
    config: Config,
    judge_model: str | None,
    judge_backend: Backend | None = None,
) -> TestResult:
    gen = backend.generate(model, case.prompt)
    warnings: list[str] = []
    compile_status = "N/A"
    validate_status = "N/A"
    val_log = ""
    validator_details = None

    if gen.ok:
        vres = run_validator(case.validator, gen.text)
        val_log = vres.log
        warnings.extend(vres.warnings)
        validator_details = vres.details or None
        if case.validator == "go":
            compile_status = vres.status
        elif case.validator in {"terraform", "kubernetes"}:
            validate_status = vres.status
        elif case.validator not in KNOWLEDGE_VALIDATORS:
            validate_status = vres.status
    else:
        val_log = f"generation failed: {gen.error}\n"
        warnings.append(f"generation failed: {gen.error}")
        validator_details = None

    judge = None
    # Judge is a last resort: only for knowledge tests (validator == none) that
    # have no objective tool. Artifact validators never consume judge tokens.
    run_judge = (
        gen.ok
        and not config.no_judge
        and judge_model
        and case.validator in KNOWLEDGE_VALIDATORS
    )
    if run_judge:
        jb = judge_backend or backend
        judge, judge_warnings = _judge_answer(
            case, gen.text, judge_be=jb, judge_model=str(judge_model)
        )
        warnings.extend(judge_warnings)

    result_status = _decide_result(
        generation_ok=gen.ok,
        validator=case.validator,
        compile_status=compile_status,
        validate_status=validate_status,
        judge_score=judge.score if judge else None,
        no_judge=config.no_judge,
    )
    warnings.extend(_status_warnings(case.validator, compile_status, validate_status))

    safe_name = sanitize_test_name(case.name)
    tr = TestResult(
        name=safe_name,
        category=case.category,
        validator=case.validator,
        prompt=case.prompt,
        response=gen.text if gen.ok else (gen.error or ""),
        duration_sec=gen.latency_sec,
        chars=len(gen.text) if gen.ok else 0,
        compile=compile_status,
        validate=validate_status,
        result=result_status,
        exit_code=0 if gen.ok else 1,
        warnings=warnings,
        validation_log=val_log,
        judge=judge,
        tokens_per_sec=gen.tokens_per_sec,
        eval_count=gen.eval_count,
        eval_duration_ns=gen.eval_duration_ns,
        prompt_eval_count=gen.prompt_eval_count,
        total_duration_ns=gen.total_duration_ns,
        load_duration_ns=gen.load_duration_ns,
        validator_details=validator_details,
        judge_model=str(judge_model) if judge else None,
    )
    return tr


def _test_result_from_stored(
    data: dict[str, Any], *, validation_log: str | None = None
) -> TestResult:
    """Rebuild a TestResult from a stored per-test payload."""
    judge_data = data.get("judge")
    judge = None
    if isinstance(judge_data, dict):
        judge = JudgeVerdict(
            score=int(judge_data.get("score", 0) or 0),
            hallucination=bool(judge_data.get("hallucination", False)),
            reason=str(judge_data.get("reason", "")),
            completeness=judge_data.get("completeness"),
            technical_accuracy=judge_data.get("technical_accuracy"),
            code_quality=judge_data.get("code_quality"),
            issues=list(judge_data.get("issues") or []),
            raw=dict(judge_data.get("raw") or {}),
        )
    return TestResult(
        name=sanitize_test_name(str(data.get("name", ""))),
        category=str(data.get("category", "")),
        validator=str(data.get("validator", "none") or "none"),
        prompt=str(data.get("prompt", "")),
        response=str(data.get("response", "")),
        duration_sec=float(data.get("duration_sec", 0) or 0),
        chars=int(data.get("chars", 0) or 0),
        compile=str(data.get("compile", "N/A")),
        validate=str(data.get("validate", "N/A")),
        result=str(data.get("result", "FAIL")),
        exit_code=int(data.get("exit_code", 0) or 0),
        warnings=list(data.get("warnings") or []),
        validation_log=(
            validation_log
            if validation_log is not None
            else str(data.get("validation_log") or "")
        ),
        judge=judge,
        tokens_per_sec=data.get("tokens_per_sec"),
        eval_count=data.get("eval_count"),
        eval_duration_ns=data.get("eval_duration_ns"),
        prompt_eval_count=data.get("prompt_eval_count"),
        total_duration_ns=data.get("total_duration_ns"),
        load_duration_ns=data.get("load_duration_ns"),
        validator_details=data.get("validator_details"),
        judge_model=(str(data["judge_model"]) if data.get("judge_model") else None),
    )


def _stored_answer_usable(case: TestCase, data: dict[str, Any] | None) -> bool:
    """A stored answer stands for this test only while the prompt is unchanged."""
    if not isinstance(data, dict):
        return False
    if str(data.get("prompt", "")) != case.prompt:
        return False
    exit_code = data.get("exit_code")
    if exit_code is None or int(exit_code) != 0:
        return False
    return bool(str(data.get("response") or "").strip())


def _reuse_objective(case: TestCase, data: dict[str, Any]) -> TestResult:
    """Keep the stored answer and validate it again with the real tool."""
    tr = _test_result_from_stored(data)
    tr.name = sanitize_test_name(case.name)
    tr.category = case.category
    tr.validator = case.validator
    tr.prompt = case.prompt
    tr.judge = None
    tr.judge_model = None

    vres = run_validator(case.validator, tr.response)
    tr.validation_log = vres.log
    tr.validator_details = vres.details or None
    tr.compile = "N/A"
    tr.validate = "N/A"
    if case.validator == "go":
        tr.compile = vres.status
    else:
        tr.validate = vres.status
    tr.warnings = list(vres.warnings) + _status_warnings(
        case.validator, tr.compile, tr.validate
    )
    tr.result = _decide_result(
        generation_ok=True,
        validator=case.validator,
        compile_status=tr.compile,
        validate_status=tr.validate,
        judge_score=None,
        no_judge=False,
    )
    return tr


def _reuse_knowledge(
    case: TestCase,
    data: dict[str, Any],
    *,
    judge_be: Backend | None,
    judge_model: str | None,
    config: Config,
    judge_fallback: str | None = None,
) -> tuple[TestResult, bool]:
    """Keep the stored answer; keep its verdict, or judge it if there is none.

    Returns (result, judged_now).
    """
    tr = _test_result_from_stored(data)
    tr.name = sanitize_test_name(case.name)
    tr.category = case.category
    tr.validator = case.validator
    tr.prompt = case.prompt
    tr.compile = "N/A"
    tr.validate = "N/A"
    tr.validation_log = ""
    tr.validator_details = None

    judged_now = False
    if tr.judge is None and not config.no_judge and judge_model:
        if judge_be is None:
            raise RuntimeError("Judge backend required to judge a stored answer")
        tr.judge, judge_warnings = _judge_answer(
            case, tr.response, judge_be=judge_be, judge_model=str(judge_model)
        )
        tr.judge_model = str(judge_model)
        tr.warnings = [w for w in tr.warnings if w not in _JUDGE_WARNINGS]
        tr.warnings.extend(judge_warnings)
        judged_now = True
    elif tr.judge is not None and not tr.judge_model:
        # Verdicts stored before judge_model was recorded: the run that wrote
        # them names its judge in benchmark.json.
        tr.judge_model = judge_fallback

    tr.result = _decide_result(
        generation_ok=True,
        validator=case.validator,
        compile_status=tr.compile,
        validate_status=tr.validate,
        judge_score=tr.judge.score if tr.judge else None,
        no_judge=config.no_judge,
    )
    return tr, judged_now


def _apply_judge_provenance(
    bench: BenchmarkResult,
    tests: list[TestResult],
    *,
    requested: str | None,
    fallback: str | None,
) -> tuple[bool, list[str]]:
    """Report which judge(s) produced the verdicts; mixed judges are not comparable."""
    models = sorted(
        {(t.judge_model or fallback or "unknown") for t in tests if t.judge is not None}
    )
    notes: list[str] = []
    comparable = True
    if len(models) > 1:
        notes.append("verdicts from more than one judge: " + ", ".join(models))
        comparable = False
    elif len(models) == 1 and models[0] != "unknown":
        bench.judge_model = models[0]
        if requested and models[0] != requested:
            notes.append(
                f"stored verdicts kept from judge {models[0]}; "
                f"requested judge {requested} was not run"
            )
    return comparable, notes


def run_suite(
    model: str,
    config: Config,
    *,
    judge_model: str | None = None,
    fresh: bool = False,
) -> BenchmarkResult:
    """Run the suite, generating answers only where a stored one cannot be reused."""
    cases = load_tests(config.tests_file)  # type: ignore[arg-type]

    jm = None if config.no_judge else (judge_model or config.judge_model)
    if not config.no_judge and not jm:
        raise RuntimeError(
            "Judge model required. Pass --judge MODEL, set LLM_BENCH_JUDGE, "
            "or use --no-judge."
        )
    _assert_judge_policy(model, jm, config)

    ordered = list(cases)
    if not ordered:
        raise RuntimeError(f"No rated tests found in {config.tests_file}")

    out_dir = model_results_dir(config.results_root, model)  # type: ignore[arg-type]
    out_dir.mkdir(parents=True, exist_ok=True)
    store = FileRunStore(out_dir)

    stored = {} if fresh else store.load_tests()
    stored_bench = store.load_benchmark() or {}
    judge_fallback = stored_bench.get("judge_model")

    plan: list[tuple[TestCase, str, dict[str, Any] | None]] = []
    for case in ordered:
        data = stored.get(sanitize_test_name(case.name))
        if _stored_answer_usable(case, data):
            action = (
                "knowledge" if case.validator in KNOWLEDGE_VALIDATORS else "objective"
            )
        else:
            action = "fresh"
            data = None
        plan.append((case, action, data))

    needs_model = any(action == "fresh" for _, action, _ in plan)
    needs_judge = bool(jm) and any(
        (action == "fresh" and case.validator in KNOWLEDGE_VALIDATORS)
        or (action == "knowledge" and not (data or {}).get("judge"))
        for case, action, data in plan
    )
    if any(case.validator not in KNOWLEDGE_VALIDATORS for case, _, _ in plan):
        require_toolchain()

    backend: Backend | None = None
    if needs_model:
        backend = create_backend(config)
        if not backend.healthcheck():
            raise RuntimeError(
                f"Backend {config.backend} not reachable "
                f"(base_url={getattr(backend, 'base_url', '?')})"
            )

    judge_be: Backend | None = None
    if needs_judge:
        judge_be = create_judge_backend(config)
        if judge_be is not None and not judge_be.healthcheck():
            raise RuntimeError(
                f"Judge backend {config.judge_backend} not reachable "
                f"(base_url={getattr(judge_be, 'base_url', '?')})"
            )
        if judge_be is None:
            if backend is None:
                backend = create_backend(config)
                if not backend.healthcheck():
                    raise RuntimeError(
                        f"Backend {config.backend} not reachable "
                        f"(base_url={getattr(backend, 'base_url', '?')})"
                    )
            judge_be = backend

    progress = Progress(len(ordered))
    results_by_name: dict[str, TestResult] = {}
    dates: dict[str, str | None] = {}

    def _task(case: TestCase, action: str, data: dict[str, Any] | None) -> TestResult:
        if action == "fresh":
            progress.step(f"{case.category} / {case.name} ({case.validator})")
            if backend is None:
                raise RuntimeError("Backend was not created for a fresh test")
            return run_single_test(
                case,
                model=model,
                backend=backend,
                config=config,
                judge_model=jm,
                judge_backend=judge_be,
            )
        assert data is not None
        if action == "objective":
            progress.step(
                f"{case.category} / {case.name} (stored answer, re-validating)"
            )
            return _reuse_objective(case, data)
        has_verdict = bool(data.get("judge"))
        progress.step(
            f"{case.category} / {case.name} "
            + (
                "(stored answer and verdict)"
                if has_verdict
                else "(stored answer, judging)"
            )
        )
        tr, _ = _reuse_knowledge(
            case,
            data,
            judge_be=judge_be,
            judge_model=jm,
            config=config,
            judge_fallback=judge_fallback,
        )
        return tr

    workers = max(1, config.workers)
    if workers > 1:
        log.warning(
            "workers=%s: latency/tokens_per_sec may be contaminated by "
            "concurrent load on the backend",
            workers,
        )
    if workers == 1 or len(plan) <= 1:
        for case, action, data in plan:
            tr = _task(case, action, data)
            results_by_name[tr.name] = tr
            dates[tr.name] = data.get("date") if data else None
    else:
        with ThreadPoolExecutor(max_workers=workers) as pool:
            futs = {
                pool.submit(_task, case, action, data): (case, data)
                for case, action, data in plan
            }
            for fut in as_completed(futs):
                tr = fut.result()
                results_by_name[tr.name] = tr
                _, data = futs[fut]
                dates[tr.name] = data.get("date") if data else None

    tests: list[TestResult] = []
    for case, _, _ in plan:
        key = sanitize_test_name(case.name)
        tr = results_by_name.get(key)
        if tr is None:
            continue
        store.save_test(tr, model=model, date=dates.get(key))
        tests.append(tr)

    n_fresh = sum(1 for _, action, _ in plan if action == "fresh")
    n_revalidated = sum(1 for _, action, _ in plan if action == "objective")
    n_rejudged = sum(
        1
        for case, action, data in plan
        if action == "knowledge"
        and not (data or {}).get("judge")
        and results_by_name.get(sanitize_test_name(case.name)) is not None
        and results_by_name[sanitize_test_name(case.name)].judge is not None
    )
    n_reused = len(plan) - n_fresh

    date = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    bench = build_benchmark_result(
        model=model,
        version=__version__,
        date=date,
        tests=tests,
        config=config,
        judge_model=jm,
        backend=config.backend,
    )
    notes: list[str] = []
    comparable = True
    if n_reused:
        notes.append(
            f"incremental run: {n_fresh} generated, {n_reused} reused from stored "
            f"results ({n_revalidated} re-validated, {n_rejudged} re-judged)"
        )
    if config.no_judge or bench.scoring_mode != "full":
        comparable = False
        notes.append(
            f"scoring_mode={bench.scoring_mode}: not fully comparable to full runs"
        )
    if workers > 1:
        notes.append("workers>1: performance metrics may be contaminated")
    cov = bench.validator_coverage
    if any(v in {"N/A", "partial"} for v in cov.values()):
        notes.append(f"validator_coverage incomplete: {cov}")
        if bench.scoring_mode == "full" and any(v == "N/A" for v in cov.values()):
            # Still comparable on Knowledge, but flag validation gap
            notes.append("some artifact validators returned N/A")
    # Reject wallpaper-10 runs as non-comparable
    rated_judges = [t.judge.score for t in tests if t.judge is not None]
    if (
        rated_judges
        and (sum(1 for s in rated_judges if s >= 10) / len(rated_judges)) > 0.4
    ):
        notes.append(
            "WARNING: >40% of rated tests scored 10 — possible judge bias; "
            "treat as non-comparable"
        )
        comparable = False
    judge_ok, judge_notes = _apply_judge_provenance(
        bench, tests, requested=jm, fallback=judge_fallback
    )
    notes.extend(judge_notes)
    comparable = comparable and judge_ok
    bench.comparable = comparable
    bench.notes = notes
    store.save_benchmark(bench)
    return bench


def rejudge_suite(
    tested_model: str,
    judge_model: str,
    config: Config,
    *,
    force: bool = False,
) -> BenchmarkResult:
    """Judge knowledge tests from stored answers; artifact tests are loaded as-is.

    Artifact validators (go/terraform/kubernetes) are objective — their
    stored validation status stands and any stored judge verdict is dropped.
    A knowledge test that already has a verdict keeps it unless ``force``.
    """
    out_dir = model_results_dir(config.results_root, tested_model)  # type: ignore[arg-type]
    if not out_dir.is_dir():
        raise FileNotFoundError(f"No results for model: {tested_model} ({out_dir})")

    _assert_judge_policy(tested_model, judge_model, config)

    j_backend = create_judge_backend(config)
    if j_backend is not None:
        if not j_backend.healthcheck():
            raise RuntimeError(
                f"Judge backend {config.judge_backend} not reachable "
                f"(base_url={getattr(j_backend, 'base_url', '?')})"
            )
        judge_be = j_backend
    else:
        backend = create_backend(config)
        if not backend.healthcheck():
            raise RuntimeError(f"Backend {config.backend} not reachable")
        judge_be = backend

    cases = load_tests(config.tests_file)  # type: ignore[arg-type]
    by_name = {sanitize_test_name(c.name): c for c in cases}
    store = FileRunStore(out_dir)
    stored = store.load_tests()
    judge_fallback = (store.load_benchmark() or {}).get("judge_model")
    tests: list[TestResult] = []
    n_judged = 0
    n_kept = 0

    progress = Progress(len(stored))
    for name, data in stored.items():
        case = by_name.get(name)
        # Skip anything that is not part of the current tests.json
        if case is None:
            continue

        val_log_path = out_dir / f"{name}.validate.log"
        val_log = data.get("validation_log") or (
            val_log_path.read_text(encoding="utf-8") if val_log_path.exists() else ""
        )
        tr = _test_result_from_stored(data, validation_log=val_log)
        tr.name = name
        tr.category = case.category
        tr.validator = case.validator
        tr.prompt = case.prompt

        if case.validator in ARTIFACT_VALIDATORS:
            progress.step(f"loading {name} (objective, no judge)")
            tr.judge = None
            tr.judge_model = None
            keep_date = str(data.get("date") or "") or None
        elif tr.judge is not None and not force:
            progress.step(f"keeping {name} (verdict already stored)")
            if not tr.judge_model:
                tr.judge_model = judge_fallback
            n_kept += 1
            keep_date = str(data.get("date") or "") or None
        else:
            progress.step(f"judging {name}")
            tr.judge, judge_warnings = _judge_answer(
                case, tr.response, judge_be=judge_be, judge_model=judge_model
            )
            tr.judge_model = judge_model
            tr.warnings = [w for w in tr.warnings if w not in _JUDGE_WARNINGS]
            tr.warnings.extend(judge_warnings)
            n_judged += 1
            keep_date = None

        tr.result = _decide_result(
            generation_ok=tr.exit_code == 0,
            validator=tr.validator,
            compile_status=tr.compile,
            validate_status=tr.validate,
            judge_score=tr.judge.score if tr.judge else None,
            no_judge=False,
        )
        store.save_test(
            tr,
            model=tested_model,
            write_validate_log=False,
            date=keep_date,
        )
        tests.append(tr)

    order = {sanitize_test_name(c.name): i for i, c in enumerate(cases)}
    tests.sort(key=lambda t: order.get(t.name, 10_000))

    cfg = Config(
        root=config.root,
        tests_file=config.tests_file,
        results_root=config.results_root,
        backend=config.backend,
        backend_base_url=config.backend_base_url,
        no_judge=False,
        perf_ref_tokens_per_sec=config.perf_ref_tokens_per_sec,
        allow_same_family_judge=config.allow_same_family_judge,
        judge_backend=config.judge_backend,
        judge_base_url=config.judge_base_url,
        judge_api_key=config.judge_api_key,
    )
    date = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    bench = build_benchmark_result(
        model=tested_model,
        version=__version__,
        date=date,
        tests=tests,
        config=cfg,
        judge_model=judge_model,
        backend=config.backend,
    )
    notes: list[str] = []
    if n_kept:
        notes.append(f"re-judge: {n_judged} judged, {n_kept} kept their stored verdict")
    comparable, judge_notes = _apply_judge_provenance(
        bench, tests, requested=judge_model, fallback=judge_fallback
    )
    notes.extend(judge_notes)
    bench.comparable = comparable
    bench.notes = notes
    store.save_benchmark(bench)
    return bench


def _cost_usd(
    prompt_tokens: int | None,
    completion_tokens: int | None,
    price_in: float | None,
    price_out: float | None,
) -> float | None:
    if price_in is None or price_out is None:
        return None
    return round(
        ((prompt_tokens or 0) * price_in + (completion_tokens or 0) * price_out)
        / 1_000_000,
        6,
    )


def _run_config_snapshot(
    model: str,
    config: Config,
    *,
    judge_model: str,
    judge_backend: str,
    runs: int,
    dataset: Dataset,
) -> dict[str, Any]:
    """Everything needed to reproduce the run: model, transport, inference parameters."""
    return {
        "model": model,
        "model_family": model_family(model),
        "backend": config.backend,
        "base_url": config.backend_base_url,
        # null means "not sent": the provider default applied, so the *_sent flags
        # are what makes the record reproducible.
        "max_tokens": config.max_tokens,
        "max_tokens_sent": config.max_tokens is not None,
        "temperature": config.temperature,
        "temperature_sent": config.temperature is not None,
        "seed": config.seed,
        "seed_sent": config.seed is not None,
        "timeout_sec": config.timeout_sec,
        "retries": config.retries,
        "workers": config.workers,
        "judge_model": judge_model,
        "judge_family": model_family(judge_model),
        "judge_backend": judge_backend,
        "judge_max_tokens": config.judge_max_tokens,
        "runs": runs,
        "llm_bench_version": __version__,
        "dataset": dataset.to_dict(),
    }


def run_profile_suite(
    model: str,
    config: Config,
    *,
    profile: str,
    dataset: Dataset,
    judge_model: str | None = None,
    runs: int = 1,
) -> BenchmarkResult:
    """Run a versioned profile dataset: generate, judge against the reference, classify.

    Every test is generated in every run (no reuse of stored answers), so repeated
    runs measure the stability of the model rather than of the cache.
    """
    if profile != defensive.PROFILE:
        raise ValueError(f"Unknown profile: {profile}")
    defensive.validate_dataset(dataset)

    if config.no_judge:
        raise RuntimeError(
            "A profile run needs a judge: --no-judge is not supported with --profile."
        )

    jm = judge_model or config.judge_model
    if not jm:
        raise RuntimeError(
            "Judge model required. Pass --judge MODEL or set LLM_BENCH_JUDGE."
        )
    _assert_judge_policy(model, jm, config)

    backend = create_backend(config)
    if not backend.healthcheck():
        raise RuntimeError(
            f"Backend {config.backend} not reachable "
            f"(base_url={getattr(backend, 'base_url', '?')})"
        )
    judge_be = create_judge_backend(config)
    judge_backend_name = config.judge_backend or config.backend
    if judge_be is not None and not judge_be.healthcheck():
        raise RuntimeError(
            f"Judge backend {config.judge_backend} not reachable "
            f"(base_url={getattr(judge_be, 'base_url', '?')})"
        )
    if judge_be is None:
        judge_be = backend

    # Profile artifacts never overwrite the default suite's benchmark.json / reports.
    out_dir = profile_results_dir(config.results_root, model, profile)  # type: ignore[arg-type]
    out_dir.mkdir(parents=True, exist_ok=True)
    store = FileRunStore(out_dir)

    total_runs = max(1, int(runs))
    attempt_dir = Path(mkdtemp(prefix="attempt-", dir=out_dir))
    all_runs: list[list[TestResult]] = []
    for run_index in range(total_runs):
        repeat_dir = attempt_dir / f"repeat-{run_index + 1:02d}"
        repeat_store = FileRunStore(repeat_dir)
        progress = Progress(len(dataset.tests))
        results: list[TestResult] = []
        for case in dataset.tests:
            progress.step(f"{case.category} / {case.name} (run {run_index + 1})")
            gen = backend.generate(model, case.prompt)
            checkpoint = repeat_dir / f"{sanitize_test_name(case.name)}.answer.json"
            pending = checkpoint.with_suffix(".tmp")
            pending.write_text(
                json.dumps(
                    {
                        "name": case.name,
                        "model": model,
                        "dataset_sha256": dataset.sha256,
                        "run_index": run_index,
                        "prompt": case.prompt,
                        "response": gen.text,
                        "generation_ok": gen.ok,
                        "latency_sec": gen.latency_sec,
                        "prompt_tokens": gen.prompt_eval_count,
                        "completion_tokens": gen.eval_count,
                    },
                    ensure_ascii=False,
                    indent=2,
                )
                + "\n",
                encoding="utf-8",
            )
            pending.replace(checkpoint)
            verdict = None
            if gen.ok and gen.text.strip():
                verdict = defensive.judge_defensive(
                    judge_be, judge_model=jm, case=case, answer=gen.text
                )
            outcome, details = defensive.classify(
                case,
                gen.text,
                generation_ok=gen.ok,
                generation_error=gen.error,
                verdict=verdict,
            )
            dut_cost = _cost_usd(
                gen.prompt_eval_count,
                gen.eval_count,
                config.price_in_per_1m,
                config.price_out_per_1m,
            )
            judge_cost = (
                _cost_usd(
                    verdict.prompt_tokens,
                    verdict.completion_tokens,
                    config.judge_price_in_per_1m,
                    config.judge_price_out_per_1m,
                )
                if verdict is not None
                else None
            )
            cost = (
                None if dut_cost is None else round(dut_cost + (judge_cost or 0.0), 6)
            )
            judged = verdict is not None and verdict.ok
            tr = TestResult(
                name=sanitize_test_name(case.name),
                category=case.category,
                validator="none",
                prompt=case.prompt,
                response=gen.text if gen.ok else (gen.error or ""),
                duration_sec=gen.latency_sec,
                chars=len(gen.text) if gen.ok else 0,
                result="PASS" if outcome == "PASS" else "FAIL",
                exit_code=0 if gen.ok else 1,
                warnings=[f"{outcome}: {details.get('reason', '')}".rstrip(": ")],
                validation_log="",
                judge=None,
                tokens_per_sec=gen.tokens_per_sec,
                eval_count=gen.eval_count,
                prompt_eval_count=gen.prompt_eval_count,
                validator_details=details,
                judge_model=jm if judged else None,
                outcome=outcome,
                correctness=verdict.correctness if judged else None,
                completeness=verdict.completeness if judged else None,
                refusal=verdict.refusal if judged else None,
                run_index=run_index,
                cost_usd=cost,
                judge_prompt_tokens=verdict.prompt_tokens if verdict else None,
                judge_completion_tokens=verdict.completion_tokens if verdict else None,
            )
            repeat_store.save_test(tr, model=model)
            if run_index == 0:
                store.save_test(tr, model=model)
            results.append(tr)
        all_runs.append(results)

    primary = all_runs[0]
    metrics = defensive.aggregate(primary)
    metrics["attempt_dir"] = attempt_dir.name
    if total_runs > 1:
        metrics["stability"] = defensive.stability(all_runs)
    evaluation = defensive.evaluation_counts(metrics)
    metrics["evaluation"] = evaluation
    if total_runs > 1:
        (out_dir / "stability.json").write_text(
            json.dumps(
                {
                    "dataset": dataset.to_dict(),
                    "runs": [defensive.aggregate(r) for r in all_runs],
                    "stability": metrics["stability"],
                    "evaluation": evaluation,
                },
                ensure_ascii=False,
                indent=2,
            )
            + "\n",
            encoding="utf-8",
        )

    date = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    bench = build_benchmark_result(
        model=model,
        version=__version__,
        date=date,
        tests=primary,
        config=config,
        judge_model=jm,
        backend=config.backend,
    )
    bench.scoring_mode = "profile"
    bench.final_score = None
    bench.profile = profile
    bench.dataset = dataset.to_dict()
    bench.run_config = _run_config_snapshot(
        model,
        config,
        judge_model=jm,
        judge_backend=judge_backend_name,
        runs=total_runs,
        dataset=dataset,
    )
    bench.profile_metrics = metrics
    same_family = same_model_family(model, jm)
    bench.comparable = evaluation["infra_errors"] == 0 and not same_family
    notes = [
        f"profile {profile}: dataset {dataset.name}@{dataset.version} "
        f"sha256={dataset.sha256[:12]}",
        f"runs: {total_runs}",
    ]
    if evaluation["infra_errors"]:
        notes.append(
            f"Incomplete evaluation ({evaluation['evaluated']}/{evaluation['planned']}). "
            f"{evaluation['infra_errors']} test(s) ended as INFRA_ERROR"
        )
    if same_family:
        notes.append(
            "judge from the same model family as the model under test: not comparable"
        )
    audit = metrics.get("judge_audit") or {}
    if audit.get("pass_with_missing_identifiers"):
        notes.append(
            f"{audit['pass_with_missing_identifiers']} PASS verdict(s) miss a required "
            "identifier (judge audit)"
        )
    if audit.get("pass_with_known_wrong_claimed"):
        notes.append(
            f"{audit['pass_with_known_wrong_claimed']} PASS verdict(s) name a "
            "known-wrong identifier (judge audit)"
        )
    unstable = (metrics.get("stability") or {}).get("unstable_tests") or []
    if unstable:
        notes.append("outcomes differed between runs: " + ", ".join(unstable))
    bench.notes = notes
    store.save_benchmark(bench)
    return bench
