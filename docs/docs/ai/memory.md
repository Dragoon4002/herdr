---
sidebar_position: 4
title: Agent Memory
---

# Agent Memory


All memory is in Postgres (pgvector). HCS is a tamper-proof audit log only, never a retrieval source.

| Layer | What | Storage | Retrieval |
|---|---|---|---|
| **Working** | current chat + triggering event | `agent.sessions`, `agent.messages` via ADK Go session interface | last N messages + rolling summary |
| **Decision history** | every committee run + later outcome | `agent.decisions`, `agent.outcomes` | plain SQL by asset/date |
| **Lessons** | after grading, the LLM writes a short reflection | `agent.lessons` + pgvector | similar situations (asset, regime, setup) injected into bull/bear/PM prompts |
| **User profile** | goals, risk appetite, preferences | `agent.user_profile` | always in system prompt; agent **proposes** edits, user confirms |

```mermaid
flowchart LR
  D["Committee decision"] --> DEC[("agent.decisions")]
  DEC --> G["Daily settle: grade vs realized price"]
  G --> OUT[("agent.outcomes")]
  OUT --> LW["Lesson writer (LLM)"]
  LW --> LES[("agent.lessons + pgvector")]
  LES -- "similar situations" --> PR["bull / bear / PM prompts"]
  PR --> D
```

- Lessons are post-outcome reflections, so the agent improves from its own track record.
- Embeddings are provider-agnostic: Ollama (`nomic-embed-text`) or any OpenAI-compatible endpoint. **No embedding model falls back to Postgres full-text** (`tsv`) and never blocks setup.
- No separate vector DB: pgvector is enough.
