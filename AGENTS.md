# AGENTS.md — Project Guidance

This document guides the agent building the **luge** Go CLI coding agent MVP.

---

## Source of Truth

**PLAN.md** is the authoritative task list. Follow it in order (Phase 1 → Phase 4). Each checkbox is a discrete unit of work.

---

## Tech Stack

| Component | Choice | Why |
|---|---|---|
| Language | Go 1.21+ | Single binary, fast compile, great CLI ecosystem |
| Agent framework | `github.com/darkostanimirovic/agentkit` | OpenAI Responses API + Chat Completions API + Anthropic Messages API, tool calling, streaming, builder pattern, no magic |
| CLI | `github.com/spf13/cobra` | Standard Go command structure |
| Config | `github.com/joho/godotenv` + `github.com/BurntSushi/toml` | `.env` file loading + TOML config |
| TUI | `github.com/charmbracelet/bubbletea` + `lipgloss` | Terminal UI framework |
| Session | `github.com/mattn/go-sqlite3` | SQLite persistence |
| HTTP | Go `net/http` stdlib | Zero external deps for the CLI shell |
| Terminal I/O | Go `fmt`/`bufio` stdlib | Simple stdout/stderr for MVP |

---

## Build Commands

```bash
# From project root
go mod tidy
go build -o luge ./src        # produces ./luge binary
go build -o ~/go/bin/luge ./src  # install to ~/go/bin/luge
go vet ./...                  # must be clean
go test ./...                 # if tests added
```

Binary installs to `~/go/bin/luge` (ensure that dir is on PATH).

---

## Conventions

- **Go style**: idiomatic Go — `gofmt`, `go vet` clean, error values named `err`, early returns
- **File size**: keep each file under 400 lines; split if growing beyond that
- **Error handling**: never panic for expected failures. Tool errors are returned to the LLM as structured results.
- **Paths**: all relative file paths resolve against the agent's working directory (cwd)
- **No hardcoded secrets**: use `${OPENAI_API_KEY}` style env vars; provide `.env.example`
- **Comments**: doc-comments on exported symbols; inline comments only when non-obvious

---

## Config Folder

On first run, luge creates `~/.luge-coder/` with:

| File | Purpose |
|------|---------|
| `config.toml` | Persistent configuration (TOML format) |
| `system-prompt.md` | Custom system prompt (user-editable) |
| `sessions/sessions.db` | SQLite database for session persistence |

### Configuration priority (highest first)

1. CLI flags (`--model`, `--base-url`, `--api-style`, `--cwd`, `--system-prompt`)
2. Environment variables
3. `~/.luge-coder/config.toml`
4. `~/.luge-coder/config.json` (backward compatibility fallback)
5. `.env` file (via godotenv)
6. Built-in defaults

### config.toml format

```toml
[model]
name = "gpt-4o-mini"
api_style = "responses"
max_iterations = 10

[provider]
base_url = "https://api.openai.com/v1"

[api_keys]
openai = ""
opencode = ""
openrouter = ""

[behavior]
auto_edit = false

[session]
persist = true
db_path = "sessions/sessions.db"
```

API keys in `config.toml` are optional — env vars are preferred for security. If present, they are used as fallback after env vars.

### Custom system prompt

If `~/.luge-coder/system-prompt.md` exists, its contents are used as the agent's system prompt. Otherwise, the built-in default is used. The `--system-prompt` flag can override with a file path or literal string.

---

## Environment Variables

| Env Var | Purpose | Default |
|---|---|---|
| OPENAI_API_KEY | OpenAI API key | required (or fallback) |
| OPENCODE_API_KEY | opencode-go API key (fallback) | optional |
| OPENROUTER_API_KEY | OpenRouter API key (fallback) | optional |
| OPENAI_BASE_URL | LLM endpoint base URL | `https://api.openai.com/v1` |
| OPENAI_MODEL | Model name | `gpt-4o-mini` |
| OPENAI_API_STYLE | API style: `responses`, `chat`, or `messages` | `responses` |
| OPENAI_MAX_ITERATIONS | Max agent loop iterations | 10 |
| LUGE_SESSION_ID | Resume a specific session by ID | — |
| LUGE_LIST_SESSIONS | List past sessions (`1` to enable) | — |
| LUGE_NO_SAVE | Disable session persistence (`1` to disable) | — |
| LUGE_AUTO_EDIT | Auto-approve file edits (`1` to enable) | — |

API key fallback chain: `OPENAI_API_KEY` → `OPENCODE_API_KEY` → `OPENROUTER_API_KEY` → `config.toml api_keys` → `config.json api_keys`.

---

## Architecture Notes

### Project Structure

```
src/
├── main.go                      # cobra CLI entry, flags
├── config/
│   ├── config.go                # config struct, env var loading, config folder support
│   ├── config_toml.go           # TOML config loading, backward-compat JSON loading
│   ├── provider.go              # provider dispatch (responses / chat / messages)
│   ├── responses_api.go         # OpenAI Responses API impl
│   ├── chat_completions.go      # Chat Completions API types + conversion
│   └── chat_stream.go           # Chat Completions SSE stream reader
│   └── messages_api.go          # Anthropic Messages API impl
├── agent/
│   ├── agent.go                 # agentkit agent creation, tool registration
│   ├── tools.go                 # read_file, write_file, edit_file
│   ├── shell.go                 # run_command, grep, glob (with ** support)
│   ├── approval.go              # diff approval prompts (y/n/a/q)
│   └── loop.go                  # REPL + one-shot mode, streaming, Ctrl+C
└── ui/
    ├── tui.go                   # bubbletea model, views, commands
    ├── components.go            # message list, input, header, help overlay
    └── styles.go                # lipgloss style definitions
```

### Tool contract
Each tool returns either `(result string, err error)`. On error, return a descriptive string so the LLM can self-correct:
```go
return "", fmt.Errorf("read_file: %s: %w", path, err)
```
The loop converts errors to tool-result messages the LLM can see.

### Streaming
agentkit supports streaming callbacks. Use them to print thinking chunks and tool events in real time rather than waiting for the full response.

### Command timeout
`run_command` defaults to 30s. Kill the process on timeout and return a clear error.

### grep fallback
Prefer `rg` (ripgrep) via `exec.Command` when available. If `rg` is not on PATH, fall back to a simple Go implementation that scans files line by line.

### Diff approval
File write/edit tools check `cfg.AutoEdit`. When false (interactive default), they display a unified diff and prompt `Apply this edit? (y/n/a/q)`. When true (one-shot default or `--auto-edit`), edits apply silently.

### Session persistence
SQLite database at `~/.luge-coder/sessions/sessions.db`. Each conversation is a session with a UUID. Env vars:
- `LUGE_SESSION_ID` — resume a specific session
- `LUGE_LIST_SESSIONS=1` — list past sessions
- `LUGE_NO_SAVE=1` — disable persistence for this run

---

## Constraints

- Single binary, no external service needed (except LLM API)
- Must pass `go vet ./...` and `go build ./...` clean
- Error messages → stderr; agent output → stdout

---

## Provider Compatibility

Three API styles supported:
- `responses` — OpenAI Responses API (`/v1/responses`)
- `chat` — Chat Completions API (`/v1/chat/completions`)
- `messages` — Anthropic Messages API (`/v1/messages`)

Set via `OPENAI_API_STYLE` env var or `--api-style` flag. Auto-detect: if base URL contains `opencode.ai` and style not set, defaults to `chat`. Default: `responses` for OpenAI native.

| Provider | Base URL | API Style |
|---|---|---|
| OpenAI | `https://api.openai.com/v1` | responses (default) |
| opencode-go (/messages) | `https://opencode.ai/zen/go/v1` | messages |
| opencode-go (/chat) | `https://opencode.ai/zen/go/v1` | chat |
| OpenRouter | `https://openrouter.ai/api/v1` | chat |
| Ollama | `http://localhost:11434/v1` | chat |

---

## CLI Flags

| Flag | Purpose | Default |
|---|---|---|
| --model | Model name | from env or `gpt-4o-mini` |
| --base-url | LLM endpoint URL | from env or OpenAI default |
| --api-style | `responses`, `chat`, or `messages` | from env or auto-detect |
| --cwd | Working directory | current directory |
| --system-prompt | System prompt (file path or literal) | `~/.luge-coder/system-prompt.md` |
| --auto-edit | Skip approval prompts | false (true in one-shot mode) |
| --require-approval | Require approval in one-shot mode | false |

## Working Directory

The agent runs in the directory from which it was invoked (or a `--cwd` flag override). All file tool paths are relative to this root. The system prompt should mention the working directory so the LLM understands path context.
