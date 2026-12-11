# memos

[![CI](https://github.com/mipecx/memos/actions/workflows/ci.yml/badge.svg)](https://github.com/mipecx/memos/actions/workflows/ci.yml)

A personal AI assistant with long-term memory. Runs as a terminal application (TUI) and talks to an LLM (Gemini or OpenAI).

## Features

- **Terminal chat** — Bubble Tea TUI with markdown-rendered answers and multiline input
- **Long-term memory** — episodes with vector embeddings (pgvector + text-embeddings-inference)
- **Memory commands** — `/remember` (`/r`), `/recall` (`/rc`), `/summarize_day` (`/sd`)
- **User profile** — facts are stored and injected into the context
- **Encryption** — AES-256-GCM for database records
- **Auto-maintenance** — daily log condensation on a schedule

## Architecture

```
memos/
├── cmd/bot/main.go          # Entry point, component wiring
├── internal/
│   ├── config/              # Configuration from .env
│   ├── crypto/              # AES-256-GCM encryption
│   ├── llm/                 # Gemini and OpenAI clients
│   ├── memory/              # Storage, embeddings, summarization, recall
│   └── tui/                 # Bubble Tea interface
├── Dockerfile
└── docker-compose.yml       # bot + postgres(pgvector) + tei
```

DB schema: `episodes`, `memory_embeddings` (vector 384), `user_profile`, `chat_logs`, `daily_summaries`.

Detailed roadmap in [`docs/ROADMAP.md`](docs/ROADMAP.md).

## Running

```bash
cp .env.example .env   # fill in the LLM and DB keys
docker compose up --build
```

Or run locally (requires Go 1.26, PostgreSQL with pgvector, TEI):

```bash
go run ./cmd/bot
```

### TUI commands

| Command | Action |
|---|---|
| `/remember` | Save a fact to long-term memory |
| `/recall` | Find relevant memories |
| `/summarize_day` | Summarize today's log |
| `Ctrl+C` | Exit |

## Tests

```bash
go test -race ./...
```

The PostgreSQL + pgvector and TEI integration tests are skipped by default. To run them, set `MEMOS_INTEGRATION=1` together with the `DB_*`, `ENCRYPTION_KEY` and `TEI_URL` variables from `.env`. CI runs the pgvector test against a `pgvector/pgvector` service container.
