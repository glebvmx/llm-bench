"""CLI entry: llm-bench {test,judge,compare}."""

from __future__ import annotations

import argparse
import sys
from pathlib import Path

from benchmark.core.config import (
    Config,
    model_results_dir,
    profile_results_dir,
    sanitize_model,
)
from benchmark.core.runner import rejudge_suite, run_profile_suite, run_suite
from benchmark.profiles import defensive_security as defensive
from benchmark.profiles import load_dataset
from benchmark.utils.logging import setup_logging

BACKEND_CHOICES = ["openai", "vllm", "lmstudio", "openrouter", "teamorouter"]


def _build_config(args: argparse.Namespace) -> Config:
    root = Path(__file__).resolve().parent.parent
    cfg = Config(root=root)
    if getattr(args, "backend", None):
        cfg.backend = args.backend
    if getattr(args, "base_url", None):
        cfg.backend_base_url = args.base_url
    if getattr(args, "workers", None) is not None:
        cfg.workers = args.workers
    if getattr(args, "timeout", None) is not None:
        cfg.timeout_sec = args.timeout
    if getattr(args, "retries", None) is not None:
        cfg.retries = args.retries
    if getattr(args, "no_judge", False):
        cfg.no_judge = True
    if getattr(args, "allow_same_family_judge", False):
        cfg.allow_same_family_judge = True
    if getattr(args, "judge", None):
        cfg.judge_model = args.judge
    if getattr(args, "judge_backend", None):
        cfg.judge_backend = args.judge_backend
    if getattr(args, "judge_base_url", None):
        cfg.judge_base_url = args.judge_base_url
    if getattr(args, "log_json", False):
        cfg.log_json = True
    if getattr(args, "tests", None):
        cfg.tests_file = Path(args.tests)
    if getattr(args, "results_dir", None):
        cfg.results_root = Path(args.results_dir)
    if getattr(args, "profile", None):
        cfg.profile = args.profile
    if getattr(args, "runs", None) is not None:
        cfg.runs = max(1, int(args.runs))
    return cfg


def cmd_test(args: argparse.Namespace) -> int:
    cfg = _build_config(args)
    setup_logging(log_json=cfg.log_json)

    judge = args.judge
    if judge is None and getattr(args, "judge_positional", None):
        judge = args.judge_positional
        cfg.judge_model = judge
    try:
        if cfg.profile:
            dataset = load_dataset(
                cfg.profile,
                cfg.root,
                require_reference=True,
                require_refusal_policy=True,
            )
            bench = run_profile_suite(
                args.model,
                cfg,
                profile=defensive.PROFILE,
                dataset=dataset,
                judge_model=judge,
                runs=cfg.runs,
            )
        else:
            bench = run_suite(
                args.model,
                cfg,
                judge_model=judge,
                fresh=bool(getattr(args, "fresh", False)),
            )
    except Exception as exc:
        from benchmark.core.toolchain import ToolchainError

        if isinstance(exc, ToolchainError):
            print(str(exc), file=sys.stderr)
        else:
            print(f"Error: {exc}", file=sys.stderr)
        return 1
    print()
    print("======== Summary ========")
    print(f"Model:              {bench.model}")
    final = bench.final_score
    if final is None:
        final = "n/a (profile run)" if bench.profile else "n/a"
    print(f"Final score:        {final}")
    print(f"Tests:              {len(bench.tests)}")
    out = (
        profile_results_dir(cfg.results_root, args.model, defensive.PROFILE)  # type: ignore[arg-type]
        if cfg.profile
        else model_results_dir(cfg.results_root, args.model)  # type: ignore[arg-type]
    )
    print(f"Report:             {out / 'report.md'}")
    print(f"HTML report:        {out / 'report.html'}")
    print(f"Benchmark JSON:     {out / 'benchmark.json'}")
    for note in bench.notes:
        print(f"Note:               {note}")

    from benchmark.report.console import (
        render_leaderboard,
        render_summary_sections,
        render_test_details,
    )

    print()
    print(render_summary_sections(bench))
    print()
    print(render_test_details(bench))

    board = render_leaderboard(cfg.results_root, bench)  # type: ignore[arg-type]
    if board:
        print()
        print(board)
    return 0


def cmd_judge(args: argparse.Namespace) -> int:
    cfg = _build_config(args)
    setup_logging(log_json=cfg.log_json)
    try:
        bench = rejudge_suite(
            args.tested_model,
            args.judge_model,
            cfg,
            force=bool(getattr(args, "force", False)),
        )
    except Exception as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1
    print()
    print("======== Judge Summary ========")
    print(f"Final score:        {bench.final_score}")
    print(f"Knowledge:          {bench.knowledge_score}")
    print(f"Tests:              {len(bench.tests)}")
    out = cfg.results_root / sanitize_model(args.tested_model)  # type: ignore[operator]
    print(f"Report:             {out / 'report.md'}")
    print(f"HTML report:        {out / 'report.html'}")
    for note in bench.notes:
        print(f"Note:               {note}")
    return 0


def cmd_compare(args: argparse.Namespace) -> int:
    from benchmark.compare.compare import compare_benchmarks

    setup_logging(log_json=False)
    try:
        text = compare_benchmarks(Path(args.a), Path(args.b))
    except Exception as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1
    print(text)
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        prog="llm-bench",
        description="LLM Bench — professional benchmark framework for LLMs",
    )
    sub = parser.add_subparsers(dest="command", required=True)

    p_test = sub.add_parser("test", help="Run benchmark suite")
    p_test.add_argument("model", help="Model under test")
    p_test.add_argument(
        "judge_positional",
        nargs="?",
        default=None,
        help="Optional judge model (positional)",
    )
    p_test.add_argument("--judge", default=None, help="Judge model")
    p_test.add_argument("--no-judge", action="store_true")
    p_test.add_argument(
        "--fresh",
        action="store_true",
        help="Ignore stored answers and verdicts; generate every test again",
    )
    p_test.add_argument(
        "--allow-same-family-judge",
        action="store_true",
        help="Allow judge from the same model family (not recommended)",
    )
    p_test.add_argument(
        "--backend",
        default="openrouter",
        choices=BACKEND_CHOICES,
    )
    p_test.add_argument("--base-url", default=None)
    p_test.add_argument(
        "--judge-backend",
        default=None,
        choices=BACKEND_CHOICES,
        help="Separate backend for the judge (e.g. teamorouter while DUT is openrouter)",
    )
    p_test.add_argument(
        "--judge-base-url",
        default=None,
        help="Base URL for --judge-backend (optional; openrouter has a default)",
    )
    p_test.add_argument("--workers", type=int, default=None)
    p_test.add_argument("--timeout", type=float, default=None)
    p_test.add_argument("--retries", type=int, default=None)
    p_test.add_argument("--tests", default=None, help="Path to tests.json")
    p_test.add_argument("--results-dir", default=None, help="Results root directory")
    p_test.add_argument(
        "--profile",
        default=None,
        help=(
            "Profile dataset to run instead of tests.json "
            "(e.g. defensive-security, defensive-security@1.0.0, or a dataset directory)"
        ),
    )
    p_test.add_argument(
        "--runs",
        type=int,
        default=None,
        help="Repeat a profile run N times and report metric stability",
    )
    p_test.add_argument("--log-json", action="store_true")
    p_test.set_defaults(func=cmd_test)

    p_judge = sub.add_parser("judge", help="Re-judge existing results")
    p_judge.add_argument("tested_model")
    p_judge.add_argument("judge_model")
    p_judge.add_argument(
        "--force",
        action="store_true",
        help="Re-judge knowledge tests that already have a stored verdict",
    )
    p_judge.add_argument(
        "--backend",
        default="openrouter",
        choices=BACKEND_CHOICES,
    )
    p_judge.add_argument("--base-url", default=None)
    p_judge.add_argument(
        "--judge-backend",
        default=None,
        choices=BACKEND_CHOICES,
        help="Separate backend for the judge (e.g. teamorouter)",
    )
    p_judge.add_argument("--judge-base-url", default=None)
    p_judge.add_argument("--timeout", type=float, default=None)
    p_judge.add_argument("--retries", type=int, default=None)
    p_judge.add_argument("--log-json", action="store_true")
    p_judge.set_defaults(func=cmd_judge)

    p_cmp = sub.add_parser("compare", help="Compare two benchmark.json files")
    p_cmp.add_argument("a", help="First benchmark.json")
    p_cmp.add_argument("b", help="Second benchmark.json")
    p_cmp.set_defaults(func=cmd_compare)

    args = parser.parse_args(argv)
    return int(args.func(args))


if __name__ == "__main__":
    raise SystemExit(main())
