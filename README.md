# luge

A terminal-based AI coding assistant. Connects to OpenAI-compatible LLM providers and provides tools for reading, editing, and writing files, as well as running shell commands.

## Features

- **Interactive REPL** — type requests and get AI-assisted coding help
- **One-shot mode** — run a single prompt from scripts or CI
- **TUI mode** — bubbletea-based terminal UI with message history, scrollback, and slash commands
- **Tool calling** — file read/write/edit, shell command execution, grep, glob
- **Multi-provider** — OpenAI, opencode-go, OpenRouter, Ollama, any OpenAI-compatible endpoint
- **Three API styles** — `responses` (OpenAI), `chat` (Chat Completions), `messages` (Anthropic)
- **Streaming output** — real-time thinking chunks and tool events
- **Config folder** — `~/.luge-coder/` for persistent config and custom system prompts
- **Session persistence** — SQLite database for conversation history
- **Diff approval** — y/n/a/q prompts before applying file changes
- **Single binary** — no external dependencies beyond the LLM API

## Install

```bash
go build -o luge ./src
```

This produces a standalone `./luge` executable.

To install globally:

```bash
go build -o ~/go/bin/luge ./src
```

Ensure `~/go/bin` is on your `PATH`.

## Usage

### Interactive mode (default)

```bash
luge
```

Starts a REPL. Type your request and press Enter. Ctrl+C to exit.

### One-shot mode

```bash
luge run "create a Go file that prints hello world"
```

Executes a single prompt and prints the response.

### TUI mode

```bash
luge tui
```

Launches the bubbletea-based terminal UI with message history, scrollback, role badges, spinner, help overlay, and slash commands.

### Models command

```bash
luge models
```

Lists all available models from the configured provider.

### Flags

| Flag | Description | Env override |
|------|-------------|--------------|
| `--model` | Model name | `OPENAI_MODEL` |
| `--base-url` | API base URL | `OPENAI_BASE_URL` |
| `--api-style` | API style: `responses`\|`chat`\|`messages` | `OPENAI_API_STYLE` |
| `--cwd` | Working directory | (defaults to current dir) |
| `--system-prompt` | System prompt (file path or literal string) | — |
| `--auto-edit` | Skip approval prompts for file changes | `LUGE_AUTO_EDIT=1` |
| `--require-approval` | Require approval for file changes | — |

Example:

```bash
luge --model gpt-4o --cwd /path/to/project run "refactor the auth module"
```

## Configuration

### Config folder: `~/.luge-coder/`

On first run, luge creates `~/.luge-coder/` with the following files:

| File | Purpose |
|------|---------|
| `config.toml` | Persistent configuration (TOML format) |
| `system-prompt.md` | Custom system prompt (edit to customize agent behavior) |
| `sessions/sessions.db` | SQLite database for session persistence |

Edit `config.toml` to set defaults that persist across runs. Edit `system-prompt.md` to customize the agent's behavior and personality.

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

### Configuration priority

Settings are resolved in this order (highest priority first):

1. **CLI flags** (`--model`, `--base-url`, `--api-style`, `--cwd`)
2. **Environment variables** (see below)
3. **`~/.luge-coder/config.toml`**
4. **Built-in defaults**

> **Backward compatibility:** `.env` files are still loaded (via `godotenv`). `config.json` is still read as a fallback if `config.toml` is absent.

### Environment variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `OPENAI_API_KEY` | Yes* | — | Your API key |
| `OPENCODE_API_KEY` | Yes* | — | Fallback API key (opencode-go) |
| `OPENROUTER_API_KEY` | Yes* | — | Fallback API key (OpenRouter) |
| `OPENAI_BASE_URL` | No | `https://api.openai.com/v1` | API endpoint |
| `OPENAI_API_STYLE` | No | `responses` | API style: `responses`, `chat`, or `messages` |
| `OPENAI_MODEL` | No | `gpt-4o-mini` | Model name |
| `OPENAI_MAX_ITERATIONS` | No | `10` | Max tool-use iterations |
| `LUGE_SESSION_ID` | No | — | Resume a specific session by ID |
| `LUGE_LIST_SESSIONS` | No | — | List past sessions (`1` to enable) |
| `LUGE_NO_SAVE` | No | — | Disable session persistence (`1` to disable) |
| `LUGE_AUTO_EDIT` | No | — | Auto-approve file edits (`1` to enable) |

*One of `OPENAI_API_KEY`, `OPENCODE_API_KEY`, or `OPENROUTER_API_KEY` is required.

API keys can also be stored in `~/.luge-coder/config.toml` under `[api_keys]`, but environment variables are preferred for security.

### Approval Mode

By default, interactive mode (`luge`) requires approval before applying file changes. One-shot mode (`luge run`) auto-approves changes.

Use `--auto-edit` to skip all approval prompts, or `--require-approval` to require approval in one-shot mode. Set `LUGE_AUTO_EDIT=1` to enable auto-edit via environment.

## Provider Examples

### OpenAI

```bash
OPENAI_API_KEY=sk-... luge
```

### OpenRouter (Anthropic, etc.)

```bash
OPENAI_API_KEY=sk-or-...
OPENAI_BASE_URL=https://openrouter.ai/api/v1
OPENAI_MODEL=anthropic/claude-3.5-sonnet
```

### Ollama (local models)

```bash
OPENAI_API_KEY=ollama
OPENAI_BASE_URL=http://localhost:11434/v1
OPENAI_MODEL=llama3.1
```

### Other OpenAI-compatible providers

Any provider implementing the `/v1/responses` API works. Set `OPENAI_BASE_URL` to the provider's endpoint.

### opencode-go (Anthropic Messages API)

```bash
OPENAI_BASE_URL=https://opencode.ai/zen/go/v1
OPENCODE_API_KEY=your-key
OPENAI_API_STYLE=messages
OPENAI_MODEL=minimax-m3
```

opencode-go serves the Anthropic Messages API (`/v1/messages`). Set `OPENAI_API_STYLE=messages` or use the `--api-style messages` flag. Supported models include MiniMax M3/M2.7/M2.5, Qwen3.7 Max/Plus, Qwen3.6 Plus.

### opencode-go (Chat Completions API)

```bash
OPENAI_BASE_URL=https://opencode.ai/zen/go/v1
OPENCODE_API_KEY=your-key
OPENAI_API_STYLE=chat
OPENAI_MODEL=gpt-4o-mini
```

For the Chat Completions API (`/v1/chat/completions`), set `OPENAI_API_STYLE=chat`. The API style is auto-detected when the base URL contains `opencode.ai`.

## Tools

The agent has access to these tools:

| Tool | Description |
|------|-------------|
| `read_file` | Read file contents with optional offset/limit |
| `write_file` | Create or overwrite a file |
| `edit` | Exact string find-and-replace in a file |
| `run_command` | Execute a bash command with timeout |
| `grep` | Search file contents (uses `rg` if available) |
| `glob` | Find files matching a pattern |

All relative paths resolve against the working directory (current dir or `--cwd`).

## License

MIT
