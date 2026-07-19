"""Benchmark suite runner."""

from __future__ import annotations

import json
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime
from pathlib import Path

from benchmark import __version__
from benchmark.backends.base import Backend
from benchmark.backends.factory import create_backend, create_judge_backend
from benchmark.core.config import (
    Config,
    model_results_dir,
    same_model_family,
    sanitize_test_name,
)
from benchmark.core.models import BenchmarkResult, TestCase, TestResult
from benchmark.core.scoring import (
    ARTIFACT_VALIDATORS,
    EXCLUDED_TEST_NAMES,
    build_benchmark_result,
    is_rated,
)
from benchmark.core.toolchain import require_toolchain
from benchmark.judge.client import judge_answer
from benchmark.storage.file_store import FileRunStore
from benchmark.utils.logging import get_logger
from benchmark.utils.progress import Progress
from benchmark.validators.registry import run_validator

log = get_logger(__name__)

# Judge score below this → Result FAIL (knowledge tests only)
JUDGE_PASS_THRESHOLD = 5


def load_tests(path: Path) -> list[TestCase]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, list):
        raise ValueError("tests.json must be a JSON array")
    cases = [TestCase.from_dict(item) for item in data]
    # Permanently removed from the professional suite
    removed = frozenset({"hello", "kindzadza"})
    return [c for c in cases if c.name not in removed]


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

    Artifact validators (go/terraform/kubernetes/ansible): the real tool is the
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
        elif case.validator in {"terraform", "kubernetes", "ansible"}:
            validate_status = vres.status
        elif case.validator not in {"none", ""}:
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
        and case.validator in {"none", ""}
        and not case.smoke
    )
    if run_judge:
        jb = judge_backend or backend
        judge = judge_answer(
            jb,
            judge_model=judge_model,
            category=case.category,
            prompt=case.prompt,
            response=gen.text,
            validator=case.validator,
            validation_status="N/A",
            validation_log="",
        )
        if judge.hallucination:
            warnings.append("hallucination detected")
        if "judge failure" in judge.issues:
            warnings.append("judge failure — scored as 0")

    result_status = _decide_result(
        generation_ok=gen.ok,
        validator=case.validator,
        compile_status=compile_status,
        validate_status=validate_status,
        judge_score=judge.score if judge else None,
        no_judge=config.no_judge or case.smoke,
    )
    if compile_status == "FAIL":
        warnings.append("compile failed")
    if validate_status == "FAIL" and case.validator == "terraform":
        warnings.append("invalid terraform")
    if validate_status == "N/A" and case.validator == "terraform":
        warnings.append("terraform semantic validation N/A (see validate.log Reason)")
    if validate_status == "FAIL" and case.validator == "kubernetes":
        warnings.append("invalid kubernetes")
    if validate_status == "FAIL" and case.validator == "ansible":
        warnings.append("invalid ansible")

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
        smoke=case.smoke,
        exclude_from_rating=case.exclude_from_rating,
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
    )
    return tr


def run_suite(
    model: str,
    config: Config,
    *,
    judge_model: str | None = None,
) -> BenchmarkResult:
    require_toolchain()
    cases = load_tests(config.tests_file)  # type: ignore[arg-type]
    backend = create_backend(config)
    if not backend.healthcheck():
        raise RuntimeError(
            f"Backend {config.backend} not reachable "
            f"(base_url={getattr(backend, 'base_url', '?')})"
        )

    jm = None if config.no_judge else (judge_model or config.judge_model)
    if not config.no_judge and not jm:
        raise RuntimeError(
            "Judge model required. Pass --judge MODEL, set LLM_BENCH_JUDGE, "
            "or use --no-judge."
        )
    _assert_judge_policy(model, jm, config)

    j_backend = create_judge_backend(config)
    if j_backend is not None and not j_backend.healthcheck():
        raise RuntimeError(
            f"Judge backend {config.judge_backend} not reachable "
            f"(base_url={getattr(j_backend, 'base_url', '?')})"
        )

    # Main suite: professional tests only (no smoke gate in-suite)
    ordered = [c for c in cases if not c.smoke]
    if not ordered:
        raise RuntimeError(f"No rated tests found in {config.tests_file}")

    out_dir = model_results_dir(config.results_root, model)  # type: ignore[arg-type]
    out_dir.mkdir(parents=True, exist_ok=True)
    store = FileRunStore(out_dir)

    progress = Progress(len(ordered))
    results_by_name: dict[str, TestResult] = {}

    def _run(case: TestCase) -> TestResult:
        progress.step(f"{case.category} / {case.name} ({case.validator})")
        return run_single_test(
            case,
            model=model,
            backend=backend,
            config=config,
            judge_model=jm,
            judge_backend=j_backend,
        )

    workers = max(1, config.workers)
    if workers > 1:
        log.warning(
            "workers=%s: latency/tokens_per_sec may be contaminated by "
            "concurrent load on the backend",
            workers,
        )
    if workers == 1 or len(ordered) <= 1:
        for case in ordered:
            tr = _run(case)
            results_by_name[tr.name] = tr
            store.save_test(tr, model=model)
    else:
        with ThreadPoolExecutor(max_workers=workers) as pool:
            futs = {pool.submit(_run, c): c for c in ordered}
            for fut in as_completed(futs):
                tr = fut.result()
                results_by_name[tr.name] = tr
                store.save_test(tr, model=model)

    tests = []
    for c in ordered:
        key = sanitize_test_name(c.name)
        if key in results_by_name:
            tests.append(results_by_name[key])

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
    rated_judges = [t.judge.score for t in tests if is_rated(t) and t.judge is not None]
    if (
        rated_judges
        and (sum(1 for s in rated_judges if s >= 10) / len(rated_judges)) > 0.4
    ):
        notes.append(
            "WARNING: >40% of rated tests scored 10 — possible judge bias; "
            "treat as non-comparable"
        )
        comparable = False
    bench.comparable = comparable
    bench.notes = notes
    store.save_benchmark(bench)
    return bench


def rejudge_suite(
    tested_model: str,
    judge_model: str,
    config: Config,
) -> BenchmarkResult:
    """Re-run judge over knowledge tests only; artifact tests are loaded as-is.

    Artifact validators (go/terraform/kubernetes/ansible) are objective — their
    stored validation status stands and any legacy judge verdict is dropped.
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
    by_name = {c.name: c for c in cases}
    store = FileRunStore(out_dir)
    tests: list[TestResult] = []

    files = sorted(
        p
        for p in out_dir.glob("*.json")
        if p.name not in {"benchmark.json", "report.json", "judge.json", "smoke.json"}
        and not p.name.endswith(".judge.json")
    )
    progress = Progress(len(files))
    for path in files:
        data = json.loads(path.read_text(encoding="utf-8"))
        name = sanitize_test_name(str(data["name"]))
        # Skip removed suite tests and anything not in current tests.json
        if name in EXCLUDED_TEST_NAMES or name not in by_name:
            continue
        if data.get("smoke") or data.get("exclude_from_rating"):
            continue
        case = by_name[name]
        if case.smoke or case.exclude_from_rating:
            continue

        validator = str(data.get("validator", "none"))
        is_artifact = validator in ARTIFACT_VALIDATORS
        warnings = list(data.get("warnings") or [])

        judge = None
        if not is_artifact:
            progress.step(f"judging {name}")
            judge = judge_answer(
                judge_be,
                judge_model=judge_model,
                category=data.get("category", ""),
                prompt=data.get("prompt", ""),
                response=data.get("response", ""),
                validator=validator,
                validation_status="N/A",
                validation_log="",
            )
            if judge.hallucination and "hallucination detected" not in warnings:
                warnings.append("hallucination detected")
        else:
            progress.step(f"loading {name} (objective, no judge)")

        val_log_path = out_dir / f"{name}.validate.log"
        val_log = data.get("validation_log") or (
            val_log_path.read_text(encoding="utf-8") if val_log_path.exists() else ""
        )

        tr = TestResult(
            name=name,
            category=data.get("category", ""),
            validator=validator,
            prompt=data.get("prompt", ""),
            response=data.get("response", ""),
            duration_sec=float(data.get("duration_sec", 0)),
            chars=int(data.get("chars", 0)),
            compile=str(data.get("compile", "N/A")),
            validate=str(data.get("validate", "N/A")),
            result=str(data.get("result", "FAIL")),
            exit_code=int(data.get("exit_code", 0)),
            smoke=False,
            exclude_from_rating=False,
            warnings=warnings,
            validation_log=val_log,
            judge=judge,
            tokens_per_sec=data.get("tokens_per_sec"),
            eval_count=data.get("eval_count"),
            eval_duration_ns=data.get("eval_duration_ns"),
            prompt_eval_count=data.get("prompt_eval_count"),
            total_duration_ns=data.get("total_duration_ns"),
            load_duration_ns=data.get("load_duration_ns"),
            validator_details=data.get("validator_details"),
        )
        tr.result = _decide_result(
            generation_ok=tr.exit_code == 0,
            validator=tr.validator,
            compile_status=tr.compile,
            validate_status=tr.validate,
            judge_score=judge.score if judge else None,
            no_judge=False,
        )
        store.save_test(tr, model=tested_model, write_validate_log=False)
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
    store.save_benchmark(bench)
    return bench


def run_live_smoke(model: str, config: Config) -> dict:
    """Connectivity smoke: one short generation. Does NOT write benchmark.json."""
    smoke_file = (config.root or Path(".")) / "smoke_tests.json"
    if not smoke_file.is_file():
        raise FileNotFoundError(f"smoke_tests.json not found: {smoke_file}")

    backend = create_backend(config)
    if not backend.healthcheck():
        raise RuntimeError(
            f"Backend {config.backend} not reachable "
            f"(base_url={getattr(backend, 'base_url', '?')})"
        )

    # Load smoke file directly (bypass professional-suite filter for connectivity name)
    data = json.loads(smoke_file.read_text(encoding="utf-8"))
    cases = [TestCase.from_dict(item) for item in data]
    if not cases:
        raise RuntimeError("smoke_tests.json is empty")

    smoke_cfg = Config(
        root=config.root,
        tests_file=smoke_file,
        results_root=config.results_root,
        backend=config.backend,
        backend_base_url=config.backend_base_url,
        timeout_sec=config.timeout_sec,
        retries=config.retries,
        no_judge=True,
    )
    case = cases[0]
    tr = run_single_test(
        case,
        model=model,
        backend=backend,
        config=smoke_cfg,
        judge_model=None,
    )
    ok = tr.exit_code == 0 and bool((tr.response or "").strip())
    payload = {
        "mode": "live_smoke",
        "model": model,
        "ok": ok,
        "test": tr.name,
        "duration_sec": tr.duration_sec,
        "chars": tr.chars,
        "tokens_per_sec": tr.tokens_per_sec,
        "response_preview": (tr.response or "")[:200],
        "error": None if ok else (tr.response or "empty/failed generation"),
    }

    out_dir = model_results_dir(config.results_root, model)  # type: ignore[arg-type]
    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "smoke.json").write_text(
        json.dumps(payload, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    return payload
