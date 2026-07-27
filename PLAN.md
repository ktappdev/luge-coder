# PLAN — Go CLI Coding Agent MVP

Single-binary terminal coding agent using OpenAI-compatible models and standard tools.

---

## Phase 1: Skeleton

- [x] `go mod init myagent` — initialize Go module
- [x] `src/main.go` — entry point with cobra CLI (`luge`, `luge run "prompt"`, `luge --help`)
- [x] `.env` loading — `OPENAI_API_KEY`, `OPENAI_BASE_URL` (for OpenRouter / OpenAI-compatible providers)
- [x] `src/config/config.go` — config struct (model name, API key, base URL, max iterations, working directory)

---

## Phase 2: Agent Core

- [x] `src/agent/agent.go` — agentkit agent creation with OpenAI-compatible provider, system prompt
- [x] `src/agent/loop.go` — ReAct conversation loop: stdin → agent run → stream output → repeat
- [x] Streaming output to terminal — thinking chunks, tool events, final response formatted for readability
- [x] Graceful shutdown on Ctrl+C (signal handling)

---

## Phase 3: Built-in Tools

- [x] `src/agent/tools.go` — tool registration with agentkit
- [x] `read_file(path, offset?, limit?)` — read file contents via `os.ReadFile`, offset/limit for large files
- [x] `write_file(path, content)` — create/overwrite via `os.WriteFile`, create parent dirs with `os.MkdirAll`
- [x] `edit_file(path, old_string, new_string)` — exact string find-replace (like aider/Claude Code)
- [x] `run_command(command, cwd?, timeout?)` — `exec.Command` with 30s default timeout, capture stdout/stderr
- [x] `grep(pattern, path?, glob?)` — call `rg` via `exec.Command` if available, fallback to Go-based grep
- [x] `glob(pattern, path?)` — file pattern matching via `filepath.Glob`

---

## Phase 4: Polish

- [x] Working directory context — agent knows cwd, tools resolve relative paths against it
- [x] Tool failure handling — errors returned to LLM as tool result messages (not crashes)
- [x] `README.md` — install (`go build -o luge`), usage, configuration, provider examples
- [x] Test with OpenAI (`api.openai.com`), Anthropic via OpenRouter, local model (Ollama `localhost:11434`)
- [x] `go vet ./...` and `go build ./...` clean

---

## v1 Features (post-Phase 4)

- [x] **TOML config** — `~/.luge-coder/config.toml` as primary config format (TOML, sensible defaults, priority: flags > env > toml > defaults)
- [x] **Polished TUI** — bubbletea with role badges, spinner, help overlay, code blocks, timestamps, separators
- [x] **Session persistence** — SQLite at `~/.luge-coder/sessions/sessions.db` (`LUGE_SESSION_ID`, `LUGE_LIST_SESSIONS`, `LUGE_NO_SAVE`)
- [x] **Diff approval** — `--auto-edit` / `--require-approval` flags, y/n/a/q prompts for file edits
- [x] **Anthropic Messages API** — third API style (`messages`) for `/v1/messages` endpoints
- [x] **Models subcommand** — `luge models` lists available models from configured provider
- [x] **System prompt flag** — `--system-prompt` accepts file path or literal string
- [x] **Unit tests** — config, tools, session packages

---

## File Layout

```
myagent/
├── PLAN.md
├── AGENTS.md
├── README.md
├── go.mod
├── go.sum
├── .env.example
└── src/
    ├── main.go
    ├── agent/
    │   ├── agent.go
    │   ├── tools.go
    │   ├── shell.go
    │   ├── approval.go
    │   └── loop.go
    ├── config/
    │   ├── config.go
    │   ├── config_toml.go
    │   ├── provider.go
    │   ├── responses_api.go
    │   ├── chat_completions.go
    │   ├── chat_stream.go
    │   └── messages_api.go
    ├── session/
    │   └── session.go
    └── ui/
        ├── tui.go
        ├── components.go
        └── styles.go
```

---

## Key Decisions

- **Framework**: `github.com/darkostanimirovic/agentkit` — production-quality, OpenAI Responses API, tool calling, streaming, builder pattern
- **CLI**: `github.com/spf13/cobra` — standard Go CLI structure
- **TUI**: bubbletea (`luge tui`) with message history and scrollback
- **Session persistence**: SQLite database at `~/.luge-coder/sessions/sessions.db`
- **Config format**: TOML (`config.toml`) with backward compatibility for `.env` and `config.json`
- **Single binary** — `go build -o luge` produces a standalone executable
