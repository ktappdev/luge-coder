# PLAN — Go CLI Coding Agent MVP

Single-binary terminal coding agent using OpenAI-compatible models and standard tools.

---

## Phase 1: Skeleton

- [ ] `go mod init myagent` — initialize Go module
- [ ] `src/main.go` — entry point with cobra CLI (`myagent`, `myagent run "prompt"`, `myagent --help`)
- [ ] `.env` loading — `OPENAI_API_KEY`, `OPENAI_BASE_URL` (for OpenRouter / OpenAI-compatible providers)
- [ ] `src/config/config.go` — config struct (model name, API key, base URL, max iterations, working directory)

---

## Phase 2: Agent Core

- [ ] `src/agent/agent.go` — agentkit agent creation with OpenAI-compatible provider, system prompt
- [ ] `src/agent/loop.go` — ReAct conversation loop: stdin → agent run → stream output → repeat
- [ ] Streaming output to terminal — thinking chunks, tool events, final response formatted for readability
- [ ] Graceful shutdown on Ctrl+C (signal handling)

---

## Phase 3: Built-in Tools

- [ ] `src/agent/tools.go` — tool registration with agentkit
- [ ] `read_file(path, offset?, limit?)` — read file contents via `os.ReadFile`, offset/limit for large files
- [ ] `write_file(path, content)` — create/overwrite via `os.WriteFile`, create parent dirs with `os.MkdirAll`
- [ ] `edit_file(path, old_string, new_string)` — exact string find-replace (like aider/Claude Code)
- [ ] `run_command(command, cwd?, timeout?)` — `exec.Command` with 30s default timeout, capture stdout/stderr
- [ ] `grep(pattern, path?, glob?)` — call `rg` via `exec.Command` if available, fallback to Go-based grep
- [ ] `glob(pattern, path?)` — file pattern matching via `filepath.Glob`

---

## Phase 4: Polish

- [ ] Working directory context — agent knows cwd, tools resolve relative paths against it
- [ ] Tool failure handling — errors returned to LLM as tool result messages (not crashes)
- [ ] `README.md` — install (`go build -o myagent`), usage, configuration, provider examples
- [ ] Test with OpenAI (`api.openai.com`), Anthropic via OpenRouter, local model (Ollama `localhost:11434`)
- [ ] `go vet ./...` and `go build ./...` clean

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
    │   └── loop.go
    ├── config/
    │   └── config.go
    ├── ui/
    │   └── ui.go
    └── util/
        └── util.go
```

---

## Key Decisions

- **Framework**: `github.com/darkostanimirovic/agentkit` — production-quality, OpenAI Responses API, tool calling, streaming, builder pattern
- **CLI**: `github.com/spf13/cobra` — standard Go CLI structure
- **UI**: bubbletea TUI (`luge tui`) with message history and scrollback
- **Session persistence**: SQLite database at `~/.luge-coder/sessions/sessions.db`
- **Single binary** — `go build -o myagent` produces a standalone executable
