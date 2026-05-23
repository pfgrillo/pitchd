# pitchd

**Freelance pipeline assistant for AI coding agents.**

Gives your AI agent persistent memory for leads, outreach threads, follow-ups,
and proposals — exposed via MCP stdio, HTTP API, and a CLI.

Inspired by [engram](https://github.com/Gentleman-Programming/engram) (MIT).

---

## Quick start

```bash
# 1. Set your profile
pitchd profile set \
  --name "Pablo Grillo" \
  --title "Senior Angular Developer" \
  --skills "Angular,TypeScript,Go,AWS,NgRx" \
  --bio "8+ years building high-performance Angular apps for aviation and fintech." \
  --rate 800 \
  --timezone "Europe/Madrid"

# 2. Wire up Claude Code
pitchd setup claude-code

# 3. Start prospecting
pitchd mcp   # Claude Code calls your tools
```

---

## MCP tools (20)

| Category | Tools |
|---|---|
| **Leads** | `lead_save`, `lead_search`, `lead_score`, `lead_tag`, `lead_discard`, `lead_pipeline` |
| **Outreach** | `msg_draft`, `outreach_log`, `reply_log`, `followup_schedule`, `followup_due`, `thread_view`, `thread_close` |
| **Proposals** | `stack_match`, `proposal_draft`, `proposal_close` |
| **Session** | `session_start`, `session_end`, `pipeline_view`, `stats`, `doctor` |

---

## Installation

### From source

```bash
# Requires CGO for SQLite. Replace the stub driver with a real one:
go get modernc.org/sqlite        # pure Go, no CGO
# or
go get github.com/mattn/go-sqlite3  # CGO

# Then update internal/sqlitedriver import in store.go and build:
go install ./cmd/pitchd
```

### Homebrew (coming soon)
```bash
brew tap yourname/tap
brew install pitchd
```

---

## CLI

```
pitchd mcp                    Start MCP stdio server
pitchd serve [--port 7438]    Start HTTP API
pitchd search <query>         Search leads
pitchd stats                  Pipeline stats
pitchd pipeline [status]      List leads by stage
pitchd profile set/get        Manage your profile
pitchd setup <agent>          Print MCP config
pitchd version
```

---

## Data

All data lives in `~/.pitchd/pitchd.db` (SQLite + FTS5).

```
~/.pitchd/
  pitchd.db     leads, outreach, proposals, sessions, profile
```

---

## Agent prompt (paste into your CLAUDE.md or system prompt)

```
You have access to pitchd, a freelance pipeline tool.

At the start of each session:
1. Call session_start with your goal
2. Call followup_due to check for overdue touches
3. Call pipeline_view to see the current funnel

When prospecting:
- Use lead_save to record any promising company
- Use lead_score (1–5) based on stack overlap with my skills
- Use stack_match before drafting any proposal
- Use msg_draft to generate personalized cold messages
- Always log sent messages with outreach_log
- Schedule follow-ups with followup_schedule (default: 5 days)

End each session with session_end.
```

---

## License

MIT
