"""CLI entry: llm-bench {test,judge,compare,smoke}."""

from __future__ import annotations

import argparse
import sys
from pathlib import Path

from benchmark.core.config import Config, sanitize_model
from benchmark.core.runner import rejudge_suite, run_live_smoke, run_suite
from benchmark.utils.logging import setup_logging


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
    return cfg


def cmd_test(args: argparse.Namespace) -> int:
    cfg = _build_config(args)
    setup_logging(log_json=cfg.log_json)

    # Live connectivity smoke — separate from benchmark scoring
    if getattr(args, "smoke", False):
        try:
            payload = run_live_smoke(args.model, cfg)
        except Exception as exc:
            print(f"Error: {exc}", file=sys.stderr)
            return 1
        print()
        print("======== Live smoke ========")
        print(f"Model:     {payload['model']}")
        print(f"OK:        {payload['ok']}")
        print(f"Duration:  {payload['duration_sec']}s")
        print(f"Chars:     {payload['chars']}")
        if payload.get("tokens_per_sec") is not None:
            print(f"Tok/s:     {payload['tokens_per_sec']}")
        print(f"Preview:   {payload.get('response_preview', '')!r}")
        out = cfg.results_root / sanitize_model(args.model)  # type: ignore[operator]
        print(f"Artifact:  {out / 'smoke.json'}  (benchmark.json NOT updated)")
        return 0 if payload["ok"] else 1

    judge = args.judge
    if judge is None and getattr(args, "judge_positional", None):
        judge = args.judge_positional
        cfg.judge_model = judge
    try:
        bench = run_suite(args.model, cfg, judge_model=judge)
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
    print(f"Final score:        {bench.final_score}")
    print(f"Tests:              {len(bench.tests)}")
    out = cfg.results_root / sanitize_model(args.model)  # type: ignore[operator]
    print(f"Report:             {out / 'report.md'}")
    print(f"HTML report:        {out / 'report.html'}")
    print(f"Benchmark JSON:     {out / 'benchmark.json'}")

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
        bench = rejudge_suite(args.tested_model, args.judge_model, cfg)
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


def cmd_smoke(args: argparse.Namespace) -> int:
    """Offline smoke: validators + scoring without a live model."""
    from benchmark.core.models import JudgeVerdict, TestResult
    from benchmark.core.scoring import build_benchmark_result
    from benchmark.core.toolchain import ToolchainError, require_toolchain
    from benchmark.validators.registry import run_validator

    setup_logging(log_json=False)
    try:
        require_toolchain()
    except ToolchainError as exc:
        print(str(exc), file=sys.stderr)
        return 1

    go_code = """```go
package main
import "fmt"
func main() { fmt.Println("ok") }
```"""
    go = run_validator("go", go_code)
    print(f"go validator: {go.status}")
    if go.status != "PASS":
        print(go.log)
        return 1

    k8s = run_validator(
        "kubernetes",
        """```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: demo
data:
  key: value
```""",
    )
    print(f"kubernetes validator: {k8s.status}")

    ans = run_validator(
        "ansible",
        """```yaml
- hosts: all
  become: true
  tasks:
    - name: Ping
      ansible.builtin.ping:
```""",
    )
    print(f"ansible validator: {ans.status}")

    cfg = Config()
    tests = [
        TestResult(
            name="go_quicksort",
            category="go",
            validator="go",
            prompt="x",
            response="y",
            duration_sec=1.0,
            chars=1,
            compile="PASS",
            validate="N/A",
            result="PASS",
            exit_code=0,
            judge=JudgeVerdict(score=8, hallucination=False, reason="ok"),
            tokens_per_sec=40.0,
        ),
        TestResult(
            name="sre_slo",
            category="sre",
            validator="none",
            prompt="slo",
            response="slo answer",
            duration_sec=1.0,
            chars=10,
            result="PASS",
            exit_code=0,
            judge=JudgeVerdict(score=7, hallucination=False, reason="ok"),
            tokens_per_sec=30.0,
        ),
    ]
    bench = build_benchmark_result(
        model="smoke",
        version="2.1.0",
        date="now",
        tests=tests,
        config=cfg,
        judge_model="none",
        backend="ollama",
    )
    assert all(t.name not in {"hello", "kindzadza"} for t in bench.tests)
    print(
        f"scoring ok: final={bench.final_score} "
        f"knowledge={bench.knowledge_score} validation={bench.validation_score} "
        f"tests={len(bench.tests)}"
    )
    print("smoke OK")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        prog="llm-bench",
        description="LLM Bench — professional benchmark framework for local LLMs",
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
        "--smoke",
        action="store_true",
        help="Live connectivity smoke only (does not update benchmark scores)",
    )
    p_test.add_argument(
        "--allow-same-family-judge",
        action="store_true",
        help="Allow judge from the same model family (not recommended)",
    )
    p_test.add_argument(
        "--backend",
        default="ollama",
        choices=["ollama", "openai", "vllm", "lmstudio", "openrouter"],
    )
    p_test.add_argument("--base-url", default=None)
    p_test.add_argument(
        "--judge-backend",
        default=None,
        choices=["ollama", "openai", "vllm", "lmstudio", "openrouter"],
        help="Separate backend for the judge (e.g. openrouter while DUT is ollama)",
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
    p_test.add_argument("--log-json", action="store_true")
    p_test.set_defaults(func=cmd_test)

    p_judge = sub.add_parser("judge", help="Re-judge existing results")
    p_judge.add_argument("tested_model")
    p_judge.add_argument("judge_model")
    p_judge.add_argument(
        "--backend",
        default="ollama",
        choices=["ollama", "openai", "vllm", "lmstudio", "openrouter"],
    )
    p_judge.add_argument("--base-url", default=None)
    p_judge.add_argument(
        "--judge-backend",
        default=None,
        choices=["ollama", "openai", "vllm", "lmstudio", "openrouter"],
        help="Separate backend for the judge (e.g. openrouter)",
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

    p_smoke = sub.add_parser(
        "smoke",
        help="Offline validator/scoring smoke (no live model)",
    )
    p_smoke.set_defaults(func=cmd_smoke)

    args = parser.parse_args(argv)
    return int(args.func(args))


if __name__ == "__main__":
    raise SystemExit(main())
