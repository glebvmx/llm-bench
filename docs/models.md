# Choose a model and endpoint

[Documentation](README.md) · [Backend reference](CLI.md#model-backends) · [Judges](judges.md)

The generator answers the benchmark tasks. The judge receives written
answers and a rubric. Configure the two endpoints independently when you
want to keep generation local or use separate credentials.

## Local inference

Use a server that supports a model catalog at `GET /models` and
non-streaming `POST /chat/completions` under its API base. Copy the exact
model ID from the running server. These are common local configurations.
Adjust the host and port to match your installation.

| Server | Backend | Example API base |
|---|---|---|
| vLLM | `vllm` | `http://127.0.0.1:8000/v1` |
| LM Studio | `lmstudio` | `http://127.0.0.1:1234/v1` |
| Ollama | `openai` | `http://127.0.0.1:11434/v1` |
| FreeToken | `openai` | `http://127.0.0.1:1919/v1` |

For an unauthenticated local server, use a clean shell with no hosted
credentials or inherited endpoint overrides. In particular, the CLI can
use `OPENAI_API_KEY` even at a local default URL. First inspect the catalog.

```bash
export LOCAL_BASE=http://127.0.0.1:8000/v1
curl -fsS "$LOCAL_BASE/models"
```

Set `LOCAL_MODEL_ID` to an installed ID, [prepare the sandbox](../sandbox/README.md)
and run the main suite. This example sends prompts to the local server
and skips the written judge.

```bash
./llm-bench test "${LOCAL_MODEL_ID:?Select an installed model}" \
  --backend openai --base-url "$LOCAL_BASE" \
  --openrouter-budget 0 --results-dir results-local --no-judge
```

This produces a partial score. To get written grades, [add a judge](judges.md).
A remote judge receives the task material and answers and can incur
charges. Use a local judge if that data must stay on the machine.

## Hosted inference

The [first run](getting-started.md#run-the-main-suite) uses GLM 5.2 on
OpenRouter. Use a provider's exact ID and review both API destinations
before supplying keys. For a custom OpenAI-compatible endpoint, choose
`--backend openai` and set `--base-url` to the trusted HTTPS API base.
The OpenRouter budget flag applies only at the standard OpenRouter
endpoint. Set spending limits at other providers separately.

Hosted throughput includes network and queue time. To measure local
inference, load the model locally and record the machine, serving
software, weights and inference settings alongside the report.

## Batch selection

From the checkout, list the selections offline. Neither command needs
credentials or the compiled CLI.

```bash
./scripts/run_all_models.sh --moe --list
./scripts/run_all_models.sh --list
```

The smaller selection follows the [FreeToken study](https://arxiv.org/html/2608.16157v1).
The DeepSeek ID pins the July checkpoint used in the study.

| Model | OpenRouter ID | Batch |
|---|---|---|
| GLM 5.2 | `z-ai/glm-5.2` | Both |
| DeepSeek V4 Flash 0731 | `deepseek/deepseek-v4-flash-0731` | Both |
| Qwen3.6 35B A3B | `qwen/qwen3.6-35b-a3b` | Both |
| Gemma 4 31B IT | `google/gemma-4-31b-it` | Full |
| Gemma 4 26B A4B IT | `google/gemma-4-26b-a4b-it` | Full |
| gpt-oss-20b | `openai/gpt-oss-20b` | Full |
| Qwen3-Coder 30B A3B Instruct | `qwen/qwen3-coder-30b-a3b-instruct` | Full |
| Qwen3 30B A3B | `qwen/qwen3-30b-a3b` | Full |

**The following commands make paid requests.** Configure a judge from a
different family than every selected model. Check the [batch defaults](CLI.md#batch-runs),
credentials and spending limits first. Start without profile or repeat
overrides. The first command runs the main suite, the second runs one
security profile repeat for each model.

```bash
make benchmark-moe
LLM_BENCH_PROFILE=defensive-security@1.0.0 LLM_BENCH_RUNS=1 make benchmark-moe
```

Together these request 252 fresh generations and up to 123 judge calls
before retries. Substitute `make benchmark-all` to select all eight models.
Each batch checks configuration first and then runs models sequentially.
Inspect [evaluation coverage](reports.md) for each model. A batch can
finish successfully while individual tasks still lack verdicts.
