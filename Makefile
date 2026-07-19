.PHONY: test lint benchmark report clean help

PYTHON ?= python3
MODEL ?=
JUDGE ?=
JUDGE_BACKEND ?=
RESULTS_DIR ?= results
# Prefer OpenRouter for the judge; set LLM_BENCH_API_KEY via scripts/with-secrets.sh
WITH_SECRETS ?= ./scripts/with-secrets.sh

help:
	@echo "Targets:"
	@echo "  make test       - run unit tests"
	@echo "  make lint       - black --check + ruff"
	@echo "  make benchmark  - full suite (MODEL=... [JUDGE=...] [JUDGE_BACKEND=openrouter])"
	@echo "  make report     - print path hint for latest HTML report"
	@echo "  make clean      - remove caches and local result trees"
	@echo ""
	@echo "Recommended judge (OpenRouter):"
	@echo "  make benchmark MODEL=<local> JUDGE=anthropic/claude-sonnet-4.6 JUDGE_BACKEND=openrouter"
	@echo "Local judge only if the model is strong and you trust it for rubrics."

test:
	$(PYTHON) -m pytest tests/ -q -k 'not Live'

lint:
	black --check benchmark tests
	ruff check benchmark tests

benchmark:
	@if [ -z "$(MODEL)" ]; then \
	  echo "Usage: make benchmark MODEL=<model> [JUDGE=<judge>] [JUDGE_BACKEND=openrouter]"; \
	  exit 1; \
	fi
	@runner="./llm-bench"; \
	if [ "$(JUDGE_BACKEND)" = "openrouter" ] && [ -x "$(WITH_SECRETS)" ]; then \
	  runner="$(WITH_SECRETS) ./llm-bench"; \
	fi; \
	if [ -n "$(JUDGE)" ] && [ -n "$(JUDGE_BACKEND)" ]; then \
	  $$runner test "$(MODEL)" --judge "$(JUDGE)" --judge-backend "$(JUDGE_BACKEND)"; \
	elif [ -n "$(JUDGE)" ]; then \
	  $$runner test "$(MODEL)" --judge "$(JUDGE)"; \
	else \
	  $$runner test "$(MODEL)"; \
	fi

report:
	@echo "HTML reports: $(RESULTS_DIR)/<model>/report.html"
	@echo "Sample:       examples/sample-report.html"
	@ls -1 $(RESULTS_DIR)/*/report.html 2>/dev/null || true

clean:
	find . -type d -name '__pycache__' -not -path './.git/*' -exec rm -rf {} + 2>/dev/null || true
	rm -rf .pytest_cache .mypy_cache .ruff_cache *.egg-info build dist
	rm -rf tmp cache .cache
	@echo "Note: results/ is gitignored; remove manually if desired: rm -rf results/"
