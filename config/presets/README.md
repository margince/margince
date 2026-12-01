<!-- prose:plain -->
# config/presets: ready-made model bindings

A preset is a `seeds.ai_routing` block. You can copy it into your own `config/margince.yaml`, or
point a certification run at it with `make e2e-ai ROUTING=config/presets/<name>.yaml`.

Presets are **not** read on their own. Nothing in the product loads this folder; a program reads only
the files `--config` and `--config-file` name. A file that binds a cloud vendor decides where the text of
this installation goes, so an operator must choose it; it is never inherited.

| preset | binds | needs |
|---|---|---|
| [`gemini_cloud.yaml`](gemini_cloud.yaml) | every tier to Gemini, embeddings to `gemini-embedding-001` | `GEMINI_API_KEY` |
| [`gemini_vertex_eu.yaml`](gemini_vertex_eu.yaml) | every tier to Gemini on Vertex AI at `location: eu` and embeddings at `europe-west4`, under `eu_hosted` | `GEMINI_VERTEX_SA_JSON` (a service-account key) |
| [`anthropic_cloud.yaml`](anthropic_cloud.yaml) | `local_small` and `cheap_cloud` to `claude-haiku-5-5`, `premium` and `frontier` to `claude-sonnet-5-5`, embeddings to `gemini-embedding-001`. Not yet measured | `ANTHROPIC_API_KEY` and `GEMINI_API_KEY` |
| [`openrouter_cloud.yaml`](openrouter_cloud.yaml) | every tier to an OpenRouter-brokered model | `OPENAI_COMPATIBLE_API_KEY` |
| [`openrouter_openai.yaml`](openrouter_openai.yaml) | every tier to a GPT-6 model (`gpt-6-luna`, `gpt-6-sol`, `gpt-6.1-sol`) through OpenRouter, embeddings to `text-embedding-3-large` at 1024 | `OPENAI_COMPATIBLE_API_KEY` |
| [`consumer_class_brokered.yaml`](consumer_class_brokered.yaml) | every tier to a Gemma 4 an operator could self-host, brokered, host left to the broker | `OPENAI_COMPATIBLE_API_KEY` |
| [`openrouter_cloud_eu.yaml`](openrouter_cloud_eu.yaml) | every lane, embeddings included, to Mistral's EU-region endpoint (`only: [mistral/eu]`) | `OPENAI_COMPATIBLE_API_KEY` |
| [`gemma4_local_ollama.yaml`](gemma4_local_ollama.yaml) | every tier to `gemma4:12b` on loopback Ollama, embeddings to `bge-m3`; zero egress. Not yet measured | Ollama with both models pulled, nothing else |
| [`qwen3_local_vllm.yaml`](qwen3_local_vllm.yaml) | every tier to Qwen3-14B (MLX 4-bit) on loopback vLLM, embeddings to `bge-m3` on a second vLLM; zero egress. Not yet measured | two vLLM servers started with the flags in the file's header |

`gemini_cloud.yaml` uses the provider a dev stack starts with, the Gemini Developer API, with
`gemini-3.8-flash` in `premium` and `frontier`. `margince.dev.yaml` holds a copy of the same
binding, because that file is the dev posture and has to stand alone. A test fails when the two
differ.

**A preset may reorder or omit rungs.** Each `task_ladders` entry lists at least one of that task's
own rungs. Other tasks keep their contract ladders.

The Gemini presets put Flash first on the tasks they list. Flash-Lite reads `not_supported` for
`agent_loop`, `voice_build`, `rewrite`, `draft_reply` and `summarize`, so those ladders end at Flash.
`nl_search` and `growth_fit` still list Flash-Lite second. The bands are on the certification page.

A data task updates saved bindings that still match the old preset. An operator can apply the
preset to other saved bindings. The token budget can still choose a lower tier.

`gemini_vertex_eu.yaml` binds the models of `gemini_cloud.yaml` at their thinking levels, on
Vertex AI at an EU location, under `eu_hosted`. Frontier stays on Flash, because Vertex serves no
Pro model in the EU. A location outside the EU member states (London and Zürich included)
is refused at save. The key is a service account that holds `roles/aiplatform.user`. The steps are
in [Gemini on Vertex AI, and EU data residency](../../docs/how-to/connect-a-cloud-model-provider.md#5-gemini-on-vertex-ai-and-eu-data-residency).

**Run a thinking-level test from an uncommitted copy.** A `gemini` tier can name
`thinking_level:` ([configuration.md](../../docs/reference/configuration.md)), and every record holds
the level it ran at. The certification page credits a preset only with records at the level of its
own rung. So a sibling preset that binds the same Flash-Lite at `low` reads as absent until it is
measured.

A record is filed by task, provider, model and profile, without the level. So to measure
it in place writes over the Flash-Lite records of `gemini_cloud.yaml` at the default level. Run it
from a copy you do not commit instead:

```sh
mkdir -p .tmp/aicert
sed 's/model: gemini-3.1-flash-lite }/model: gemini-3.1-flash-lite, thinking_level: low }/' \
  config/presets/gemini_cloud.yaml > .tmp/aicert/gemini_cloud_thinking_low.yaml
make e2e-ai ROUTING=.tmp/aicert/gemini_cloud_thinking_low.yaml
```

Commit the records only together with the same `thinking_level:` in `gemini_cloud.yaml`. If not,
throw them away with `git restore backend/internal/compose/aicert/records`.

`openrouter_cloud_eu.yaml` fixes the host first, and takes whatever Mistral weights that host
serves. `openrouter_cloud.yaml` instead picks the best model per tier. In
`openrouter_cloud_eu.yaml`, `premium` is the flagship of Mistral, `mistral-medium-3-5`. `frontier`
is `mistral-small-2603`, so the fallback of `premium` reaches some other upstream endpoint. Every
lane, embeddings included, names an EU-region endpoint in `only:`. An unpinned lane, or a `routing:
{}`, lets the broker serve the model from any region.

No wire that is compatible with OpenAI, and not the Ollama wire, carries a PDF file. A model on one of
them gets the text Margince reads out of the PDF instead. That holds in `document_extract`, in an
extension's request and in a certification run alike. A PDF with no text layer, such as a page scanned
as an image, is refused with that reason. To read scans like these, bind the tier to a provider whose
wire carries PDFs.

`consumer_class_brokered.yaml` is a **stand-in for a posture**. The weights are ones a customer could
run on a single 24GB card, and the host that runs the model belongs to a third party. It files under
`cloud_frontier`, where the calls go. It exists to find out which open weights carry
the product before anyone buys a GPU.

The sovereign Ollama binding of the same weights is
[`gemma4_local_ollama.yaml`](gemma4_local_ollama.yaml). It is a separate measurement under a separate
profile, and the two must not share a record file name. Its PDFs reach the model as their text, for
the reason given above.

`gemma4_local_ollama.yaml` and `qwen3_local_vllm.yaml` are `sovereign`. A certification run holds
the candidate to that profile. The judge is exempt: it is the lane's own grader, and it gets only the
corpus and the candidate's answer. So either preset may be certified with the default cloud judge.

`gemma4_local_ollama.yaml` is **not yet measured**: no record exists for it. Certify it with
`make e2e-ai ROUTING=config/presets/gemma4_local_ollama.yaml` on a machine that serves it. The Gemma weights are 12b on every tier,
because that is what a 24GB machine serves wholly on the GPU. The header of the file has the numbers.
`qwen3_local_vllm.yaml` is **not yet measured** either. Certify it with
`make e2e-ai ROUTING=config/presets/qwen3_local_vllm.yaml` with both vLLM servers up.

On the `routing:` block of the OpenRouter preset, and the measurements behind its defaults:
[docs/explanation/openrouter-upstream-choice.md](../../docs/explanation/openrouter-upstream-choice.md).
