# Memos — roadmap & checklist

Interface: **TUI (Bubble Tea)**. Telegram and the console `scanner` are out of scope unless explicitly marked.

**Legend:** `[x]` done · `[~]` partial · `[ ]` not done · `[-]` intentionally deferred / not planned (solo)

---

## How it works today (actual architecture)

Differences from the "classic" Phase 1 pipeline:

| Plan | Reality in code |
|------|-----------------|
| Every chat: TEI → top-5 episodes → LLM | **No.** Normal chat: `user_profile` + **today's** `chat_logs`. Episodes only via **`/recall`** (and indirectly via daily summarization). |
| `source_chat_id` in episodes | **Not** in the schema |
| Auto-INSERT of an episode after every reply | **No** — only `/remember`, summarization, manual fact selection after chat |
| Token budget 1500 | **No** |
| TEI down → bot works without vectors | **Partial:** chat does not crash; `/remember` and `/recall` will fail on TEI |

**Normal message pipeline (TUI):**

```
Input → INSERT chat_logs (user)
      → BuildChatSystemPrompt(profile + today's chat_logs)
      → LLM → INSERT chat_logs (bot)
      → [optional] ExtractFacts + "save?" prompt in TUI
```

**Long-term memory:**

- `/remember` (`/r`) → episodes + embedding; skeleton facts → `user_profile`
- `/recall` (`/rc`) → `daily_summaries` (chronicle) + semantic episodes → LLM synthesis
- `/summarize_day` (`/sd`) + cron maintenance → JSON summarization → `daily_summaries` + facts into episodes → clear `chat_logs`

---

## Phase 1 — Working MVP (6-8 weeks)

**Goal:** the bot works every day, remembers, and answers.

### Infrastructure

- [x] Docker Compose: `bot`, `postgres` (pgvector), `tei` (all-MiniLM-L6-v2)
- [x] Go service, direct SQL, no ORM
- [x] Config from `.env` (DB, encryption key, LLM provider)
- [x] LLM: Gemini + OpenAI-compatible
- [ ] `.env.example` + short README "how to run"
- [ ] Healthcheck / smoke test "started compose → wrote in TUI"

### DB schema

- [x] `episodes` + `memory_embeddings` (vector 384)
- [x] `user_profile` (`key`, `value_encrypted`, `is_pinned`)
- [x] `chat_logs` (short-term log, encrypted)
- [x] `daily_summaries` (day chronicle)
- [ ] `episodes.source_chat_id` (link episode to session/log)
- [-] Provenance / importance / contradiction (Phase 3+)

### Security

- [x] AES-256-GCM at rest (`internal/crypto`)
- [x] Key only from env
- [x] Encrypt `chat_logs` and episodes

### Memory & retrieval

- [x] Sidecar TEI + pgvector cosine search
- [x] `MemoryManager.AddMemory` / `SearchRelevantMemory`
- [~] **Context in normal chat:** profile + today's logs (not top-5 episodes)
- [x] Isolation: archive (`/recall`, summaries) vs operational day (`chat_logs`)
- [ ] Top-3 episodes in **every** request (if returning to the classic MVP pipeline)
- [ ] Token Budgeting Guard (~1500 tokens, prompt trimming)
- [ ] Degraded mode: TEI down → chat OK, recall/remember with a clear system message

### TUI (instead of scanner / Telegram)

- [x] Bubble Tea: chat, viewport, markdown answers
- [x] Commands: `/remember` `/recall` `/summarize_day` (+ `/r` `/rc` `/sd`)
- [x] System messages (grey, no bubble)
- [x] Multiline input (`textarea`, **⌥+Enter** / Ctrl+J — newline, Enter — send)
- [x] Fact suggestion after chat (ExtractFacts + `all` / `n` / numbers)
- [ ] `/help` in TUI (command list)
- [ ] Status line: maintenance, TEI, today's log size
- [-] Telegram `bot_handler` (not TUI — separate track if needed)

---

## Phase 1 (updated) — daily log and sessions

**Goal:** detailed per-day context + selective long-term memory.

### Short-term memory

- [x] Flat `chat_logs`, INSERT per message
- [x] Read "today" into the system prompt
- [x] Manual summarization `/summarize_day`
- [x] Auto-maintenance on schedule (`MAINTENANCE_HOUR` / `MINUTE`, 1-minute ticker)
- [~] Daily condensation: LLM → `daily_summaries` + facts into episodes + log cleanup
- [ ] Strict rule "exactly once per 24h" + clear "day closed" UX
- [ ] Daily log size limit before summarization (tokens/messages)

### Profile

- [~] `user_profile` table, read into every chat
- [x] Write profile on `/remember` + `IsProfileSkeleton` (name, stack, project...)
- [ ] Edit profile from TUI (`/profile show`, `/profile set ...`)
- [ ] Empty profile → onboarding ("what's your name, what do you do")

### Long-term memory (episodes)

- [x] Manual `/remember`
- [x] Fact extraction after "rich" messages (keywords + length)
- [~] Auto-save: only after confirmation in TUI, not in the background
- [ ] **Auto-save triggers** (rules: "decided", "my stack", topic completion...)
- [ ] Don't write the raw bot reply into episodes (currently done — **keep as a principle**)
- [ ] Tags / **session goal** (`session_goal`, tag-filtered recall)
- [ ] `source_chat_id` or `session_id` for tracing

### Attachments and long text

- [ ] Insertion of large texts (limit + TUI warning)
- [ ] File attachments (read → chunk → episodes or a separate table)
- [ ] Summarize attachment before it enters memory

---

## Phase 2 — Scoring & forgetting (3-4 weeks)

**Goal:** database does not degrade, costs are predictable.

### Schema

- [ ] `episodes.importance`, `decay_rate`, `last_accessed`
- [ ] `episodes_archive`

### Behavior

- [ ] Async importance (1-5) on INSERT
- [ ] `is_pinned` + weekly cron (don't touch pinned)
- [ ] Retention: `last_accessed > 30d` → lower importance → archive
- [ ] Token Usage Tracker (log to file per request)

### Alternative (your updated plan)

- [~] Condensation via Gemini already exists for `chat_logs` → summaries + episodes
- [ ] Strengthen the condensation prompt (hard facts vs noise)
- [ ] Merge/update the existing summary for the day (TODO in code)

---

## Phase 3 — Provenance & contradiction (4-5 weeks)

- [ ] `memory_provenance` (evidence, contradiction, confidence)
- [ ] Proximity check on INSERT (goroutine)
- [ ] Polarity markers (`not`, `never`...) — explicit contradictions
- [ ] `confidence_score < 0.2` → not in context
- [ ] `staged_profile_changes` + approval in TUI (`/review`) — **not Telegram**, TUI buttons/commands

---

## Phase 4 — Meta-Ranker & observability (2-3 weeks)

- [ ] Weighted rank: cosine + recency + importance (SQL)
- [ ] Diversity guard (top-20 → 5 with tag diversity)
- [ ] Metrics: average cosine, WARNING semantic drift
- [ ] TEI fallback → tag-based search without vectors
- [ ] CLI/TUI dashboard: episode/log counters, last maintenance

---

## Intentionally not doing (solo / TUI)

- [-] `memory_links` (causal graph) — 90% of the value without a graph
- [-] Redis Unified State — one in-process Go structure
- [-] Meta-Ranker in Phase 1 — plain cosine is enough

---

## Gemini ideas (wishlist, outside phases)

Take one at a time, without promising a "full graph":

| Idea | Realistic step in TUI |
|------|-------------------------|
| Meta-memory (what worked / didn't) | `topic_status` tag, note in episodes, don't suggest the topic again |
| Knowledge graph | Mini-links: `profile` + episode tags, no separate graph DB |
| Proactivity | On TUI startup: "last time we stopped at ..." if a summary exists |

---

## Near-term backlog

Ordered by maximum payoff for the daily TUI:

1. [ ] `/help` + maintenance/TEI status in the system line at TUI startup
2. [ ] Token guard on `BuildChatSystemPrompt` (trim old messages of the day)
3. [ ] `/profile` (show / set / list)
4. [ ] Auto-save triggers (rules + optionally an LLM classifier "worth remembering")
5. [ ] `session_tag` on the dialog + filter in `/recall`
6. [ ] TEI degraded: graceful errors in TUI, chat without vectors
7. [ ] `.env.example` + README
8. [ ] Tests: `RememberFact`, `SummarizeAndClear`, `selectedFacts` (already present) + integration with testcontainers (optional)

---

## Done / not done summary

| Block | Status |
|------|--------|
| Core: DB, encryption, TEI, episodes | **~85%** |
| Daily log + summarization | **~75%** |
| TUI + commands | **~80%** |
| Profile (full UX) | **~40%** |
| Auto-memory / triggers | **~25%** |
| Classic RAG in every request | **0%** (intentionally replaced with layers) |
| Phases 2-4 | **0%** |

**Stopping after a strengthened Phase 1 is fine:** there is already encryption, chronicle, semantic recall on demand, TUI, and daily context.

---

*Last checklist update: 2026-06-01 — synced with the `memos` repository.*
