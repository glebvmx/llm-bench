.PHONY: help build lint test integration benchmark benchmark-all benchmark-moe report clean

export RESULTS_DIR ?= results
SOURCES := $(filter-out %_test.go,$(wildcard *.go cmd/llm-bench/*.go internal/bench/*.go))
DATA := tests.json $(wildcard datasets/*/*/*.json)

help:
	@echo "make build           Build build/llm-bench and verify its SHA-256"
	@echo "make lint            Check Go formatting and run go vet"
	@echo "make test            Run fixture tests with the race detector"
	@echo "make integration     Prepare the Docker sandbox and run integration tests"
	@echo "make benchmark       Run MODEL=... with JUDGE=... and optional JUDGE_BACKEND=..."
	@echo "make benchmark-all   Run the full batch of eight OpenRouter models"
	@echo "make benchmark-moe   Run the three MoE models from the FreeToken paper"
	@echo "make report          List saved HTML reports"
	@echo "make clean           Remove the local build, keeping results"

build: build/llm-bench
	cd build && sha256sum -c SHA256SUMS

build/llm-bench: $(SOURCES) $(DATA) go.mod go.sum
	mkdir -p build
	CGO_ENABLED=0 go build -mod=readonly -trimpath -o $@ ./cmd/llm-bench
	cd build && sha256sum llm-bench > SHA256SUMS

lint:
	@files=$$(gofmt -l .) || exit 1; \
	if [ -n "$$files" ]; then printf 'Run gofmt on:\n%s\n' "$$files" >&2; exit 1; fi
	go vet ./...

test:
	bash scripts/test_batch.sh
	go test -race ./...

integration:
	bash sandbox/prepare.sh
	LLM_BENCH_SANDBOX_TEST=1 go test -count=1 -timeout 25m -run 'Test(Sandbox|FullWorkflow)' ./...

benchmark:
	@test -n "$$MODEL" || { echo 'Usage: make benchmark MODEL=... JUDGE=... [JUDGE_BACKEND=...]' >&2; exit 2; }
	@LLM_BENCH_JUDGE="$${JUDGE:-$${LLM_BENCH_JUDGE:-}}" \
	LLM_BENCH_JUDGE_BACKEND="$${JUDGE_BACKEND:-$${LLM_BENCH_JUDGE_BACKEND:-}}" \
	./llm-bench test --results-dir "$$RESULTS_DIR" -- "$$MODEL"

benchmark-all:
	./scripts/run_all_models.sh

benchmark-moe:
	./scripts/run_all_models.sh --moe

report:
	@echo "Sample: examples/sample-report.html"
	@if [ -d "$$RESULTS_DIR" ]; then find "$$RESULTS_DIR" -name report.html -type f -print; fi

clean:
	rm -f build/llm-bench build/SHA256SUMS
