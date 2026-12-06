---
sidebar_position: 3
title: LLM Connections
---

# LLM Connections


Used by the [Orchestrator](../services/orchestrator.md). Users bring any LLM: hosted API, local, or on another box.

## Supported protocols

**1. OpenAI-compatible** (`/v1/chat/completions`)

| Kind | Examples |
|---|---|
| Hosted APIs | OpenAI, OpenRouter, Groq, Together, Fireworks, DeepSeek, Mistral, xAI, Gemini (OpenAI-compat endpoint) |
| Self-hosted | Ollama, vLLM, LM Studio, llama.cpp server, TGI, LocalAI, SGLang |
| Gateways | LiteLLM proxy (also fronts Bedrock, Vertex, Azure, others) |

**2. Anthropic Messages API**: native Claude (own tool-call format, prompt caching).

Azure OpenAI, AWS Bedrock and Google Vertex work via LiteLLM only.

**Subscription logins are not offered.** Use API keys. Users with a Claude / ChatGPT subscription can drive Herdr from their own Claude Code / Codex instead ([Agent Access](../agent-access/overview.md)).

## Implementation

ADK Go is Gemini-first, so two adapters plug official SDKs into ADK's model interface:

| Adapter | SDK | Covers |
|---|---|---|
| Anthropic | `github.com/anthropics/anthropic-sdk-go` | Claude |
| OpenAI-compatible | `github.com/openai/openai-go` with `base_url` override | OpenAI, Groq, OpenRouter, Together, DeepSeek, Mistral, xAI, Ollama, vLLM, LM Studio |

**Structured output:** strict JSON schema when supported; else JSON mode + schema validation in Go; invalid output is retried with the validation error appended, then the step fails (logged, no trade). Transport errors are retried up to 3 times.

## Model requirements (enforced by test)

- Tool calling (committee + executor tools)
- Structured JSON output (strategy compiler, verdicts)
- Context of about 32k+ recommended (debates are long)

## Connections and roles

Add **connections**, then map each **role** to a connection and model. The roles are `default`, `quick` and `deep`:

- `quick`: analysts and legends
- `deep`: researchers, trader, risk team and PM
- `default`: chat and everything else

Embeddings are configured separately (`/llm/embedding`). Simple setups use one connection for every role.

## Connection fields

| Field | Example |
|---|---|
| Type | OpenAI-compatible / Anthropic |
| Base URL | `https://llm.mybox.lan:8000/v1` |
| API key | bearer token (optional; none for open Ollama) |
| Extra headers | `CF-Access-Client-Id`, basic auth, proxy token |
| TLS | `verify` (default) / `custom_ca` / `skip` (warning) |
| Timeout | default 120s |
| Concurrency cap | `max_concurrency`, default 4 |
| Daily token budget | default 200,000 tokens per day per connection, or unlimited |
| Extra request params | JSON merged into every request, for example Groq `{"reasoning_format": "hidden"}` |
| Retry | honors `429` + `retry-after`, exponential backoff |

## Adding a connection

1. **Discover**: `GET /v1/models`, pick from the list.
2. **Test**: tool-call + JSON request, reports for example "tools OK, JSON OK, ~45 tok/s, ctx 128k". Failing models cannot be assigned to roles needing that capability.
3. **Store**: key and headers are stored encrypted in `shared.secrets` (AES-256-GCM, master key file).

### Example: Qwen on Groq

```text
Type:      OpenAI-compatible
Base URL:  https://api.groq.com/openai/v1
API key:   gsk_...
Extra:     {"reasoning_format": "hidden"}   # keeps <think> out of JSON
Cap:       3 concurrent (committee fires about 10-15 calls)
```

Use model discovery and the test button as the source of truth for model IDs and limits.

## Pitfalls handled in UI

- **`localhost` inside Docker is the container itself.** Use a LAN IP / DNS, or `host.docker.internal` for the same host.
- **Remote Ollama** needs `OLLAMA_HOST=0.0.0.0` and has no auth: put it behind a VPN or token proxy. The UI warns on plain HTTP to a public IP.
- **Privacy:** prompts contain portfolio / positions and go to whichever provider is configured.

## When the LLM is down

- **Fail closed**: no LLM means no committee and **no new trades**. Event `llm.unavailable` goes to the dashboard (and Telegram if enabled).
- Still working: risk gate, kill switch, existing stop-loss / take-profit, monitors with fixed actions.
- Optional per-role fallback, **off by default** (it sends data to another provider).

## Storage

Postgres `agent.llm_connections`, `agent.llm_roles` and `agent.llm_usage`; secrets in `shared.secrets` ([Data and coupling](../data/data-and-coupling.md)).
