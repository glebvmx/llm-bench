.PHONY: test lint benchmark benchmark-all report clean help

PYTHON ?= python3
MODEL ?=
JUDGE ?=
JUDGE_BACKEND ?=
RESULTS_DIR ?= results
# Export LLM_BENCH_API_KEY (OpenRouter key) in the shell that runs make.

help:
	@echo "Targets:"
	@echo "  make test          - run unit tests"
	@echo "  make lint          - black --check + ruff"
	@echo "  make benchmark     - full suite (MODEL=... [JUDGE=...] [JUDGE_BACKEND=teamorouter])"
	@echo "  make benchmark-all - full suite for every OpenRouter model"
	@echo "  make report        - print path hint for latest HTML report"
	@echo "  make clean         - remove caches and local result trees"
	@echo ""
	@echo "Recommended judge (teamorouter):"
	@echo "  make benchmark MODEL=google/gemma-4-26b-a4b-it JUDGE=claude-opus-5-5 JUDGE_BACKEND=teamorouter"
	@echo "Requires LLM_BENCH_API_KEY (models) and TEAMOROUTER_API_KEY (judge) in the environment."

test:
	$(PYTHON) -m pytest tests/ -q -k 'not Live'

lint:
	black --check benchmark tests
	ruff check benchmark tests

benchmark:
	@if [ -z "$(MODEL)" ]; then \
	  echo "Usage: make benchmark MODEL=<model> [JUDGE=<judge>] [JUDGE_BACKEND=teamorouter]"; \
	  exit 1; \
	fi
	@if [ -n "$(JUDGE)" ] && [ -n "$(JUDGE_BACKEND)" ]; then \
	  ./llm-bench test "$(MODEL)" --judge "$(JUDGE)" --judge-backend "$(JUDGE_BACKEND)"; \
	elif [ -n "$(JUDGE)" ]; then \
	  ./llm-bench test "$(MODEL)" --judge "$(JUDGE)"; \
	else \
	  ./llm-bench test "$(MODEL)"; \
	fi

benchmark-all:
	./scripts/run_all_models.sh

report:
	@echo "HTML reports: $(RESULTS_DIR)/<model>/report.html"
	@echo "Sample:       examples/sample-report.html"
	@ls -1 $(RESULTS_DIR)/*/report.html 2>/dev/null || true

clean:
	find . -type d -name '__pycache__' -not -path './.git/*' -exec rm -rf {} + 2>/dev/null || true
	rm -rf .pytest_cache .mypy_cache .ruff_cache *.egg-info build dist
	rm -rf tmp cache .cache
	@echo "Note: results/ is gitignored; remove manually if desired: rm -rf results/"
