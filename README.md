# metron

[![CI](https://github.com/mdabydeen/metron/actions/workflows/ci.yml/badge.svg)](https://github.com/mdabydeen/metron/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/mdabydeen/metron?display_name=tag&sort=semver)](https://github.com/mdabydeen/metron/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/mdabydeen/metron.svg)](https://pkg.go.dev/github.com/mdabydeen/metron)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/mdabydeen/metron/badge)](https://scorecard.dev/viewer/?uri=github.com/mdabydeen/metron)

A minimal, terminal-based coding agent that talks to a **local** [Ollama](https://ollama.com)
model. Its one defining constraint is **token discipline**: the model never reads a whole
file. Every look at your code goes through a narrow, budgeted tool, and large tool output is
purged from the conversation as soon as the turn that needed it is over.

The name is the Greek *metron* — a measure. That is the whole design: measure what the model
is allowed to see.

For the reasoning behind the boundary, read [A Local-First Coding Agent Needs a Measurable
Boundary](https://michaeldabydeen.com/articles/a-local-first-coding-agent-needs-a-measurable-boundary).
The article explains the design and its limits; the repository and release assets remain the
authoritative source for the implementation. If you are evaluating review practices for
agent-assisted changes rather than building a local tool, the [free AI-assisted code review
kit](https://michaeldabydeen.com/resources/review-kit.zip) provides a separate bounded exercise,
worked answer, and worksheet. It is complete without a subscription.

```
=== metron (model: qwen3.8:27b-mlx) ===
Context-disciplined terminal coder. /help for commands, /exit to quit.
config: .metron.json

metron > make Greet return "hola" instead of "hello"
[executing: find_symbol]
[executing: view_slice]
[executing: apply_patch]

Greet now returns "hola" (greet.go:4).
```

For a detailed evaluation sequence and discussion guide, read the [Metron evaluation brief](docs/evaluation-brief.md).

## Why

A 32B model on a laptop has a finite context window, and the fastest way to waste it is to
paste in a 2,000-line file so the model can change one line. metron makes that impossible:

| Budget | Default | Enforced by |
| --- | --- | --- |
| Lines per file read | 121 | `view_slice` rejects wider ranges outright |
| Characters per line | 500 | `view_slice` clips longer lines and marks the cut |
| Files listed | 60 | `list_files` truncates and says so |
| Search matches, total | 10 | `search_text` truncates and says so |
| Search matches per file | 2 | ripgrep's `--max-count` |
| Model round-trips per turn | 10 | the agent loop returns `max turns exceeded` |
| Slice retained after a turn | none | history compaction replaces it with a placeholder |
| Messages carried between turns | 60 | oldest exchanges are dropped once a turn completes |

Every one of those is configurable — see [Configuration](#configuration).

The model is told, in the system prompt, that guessing and asking for whole files are both off
the table. The tool surface is what makes that instruction enforceable rather than aspirational.

## Requirements

- **Go 1.26.12+** to build. The patch floor is security-sensitive because released binaries
  include the Go standard library.
- **A running Ollama server** with a **tool-capable** model pulled. Tool calling is not
  optional here — without it the agent cannot see your code at all. Check with
  `curl -s localhost:11434/api/tags | grep tools`.
- **[ripgrep](https://github.com/BurntSushi/ripgrep)** (`rg`) — required by `search_text`.
- **[Universal Ctags](https://ctags.io)** — needed by `find_symbol` for languages other than
  Go, which metron indexes itself. The BSD `ctags`
  shipped with macOS/Xcode does **not** work; it rejects the `--fields=+nK` flag metron
  relies on. Install it with Homebrew and put its binary directory first on `PATH`:

  ```bash
  brew install universal-ctags
  export PATH="$(brew --prefix universal-ctags)/bin:$PATH"
  ```

  The `export` applies to the current shell; add the same line to your shell profile if you
  want it to apply to future sessions.
- **git**, since `apply_patch` edits your files with `git apply`.

metron checks all of this at startup and prints a warning per problem, naming the tool that
will be unavailable and how to fix it. Nothing is fatal: a missing binary disables one tool,
and the model is told so when it tries to use it.

The test suite needs none of these — see [Testing](#testing).

## Install

With npm (Node.js 18 or later), on macOS, Linux or Windows:

```bash
npm install -g @mdabydeen/metron
```

The [npm package](https://www.npmjs.com/package/@mdabydeen/metron) contains the released binaries
and runs no install script. It does not install ripgrep, git or Universal Ctags.

To download a published binary yourself, open the [latest release](https://github.com/mdabydeen/metron/releases/latest)
and choose the archive for your platform: `darwin_arm64`, `darwin_amd64`, `linux_arm64`,
`linux_amd64`, `windows_amd64` or `windows_arm64`. Each archive includes the `metron` binary and its runtime documentation.

For a source-based install:

```bash
go install github.com/mdabydeen/metron/cmd/metron@latest
```

After downloading a release archive, extract the `metron` binary and put it on your
`PATH`. Replace the archive name with the one for your platform:

```bash
ARCHIVE=metron_0.1.0_darwin_arm64.tar.gz
mkdir -p "$HOME/.local/bin"
tar -xzf "$ARCHIVE"
install -m 0755 metron "$HOME/.local/bin/metron"
export PATH="$HOME/.local/bin:$PATH"
metron --version
metron --doctor
```

Run the first check from inside a Git repository. The project boundary is part of
metron's safety model, so `--doctor` reports `the project is not a git repository`
when it is run from a temporary directory or a folder outside a repository. Start with
the repository you want to inspect, then run the check there:

```bash
cd ~/code/my-project
metron --doctor
```

If the check reports that the configured model is missing, list the models available to
your Ollama server and set `model` in `.metron.json` (or in the home configuration file)
to one that advertises tool support:

```bash
ollama list
cp metron.example.json .metron.json
# edit .metron.json, then check again
metron --doctor
```

The built-in model name is a placeholder. `metron --setup` lists the models your server has and
saves your choice to `~/.metron/config.json`, keeping any other settings in it. A project's own
`.metron.json` is used instead of that file when there is one. `--doctor` does not download a
model or make an inference request; it reports the missing setup so you can choose the model and
project deliberately.

The archive names use the pattern `metron_<version>_<os>_<arch>.tar.gz`, or `.zip` for Windows.

**On Windows**, unzip the archive, put `metron.exe` in a folder on your `PATH`, and install
ripgrep with `winget install BurntSushi.ripgrep.MSVC`. git must be on your `PATH` too. Two
differences from macOS and Linux:

- Saved sessions and your config are protected by your user folder's permissions, not by private
  file modes, so keep projects with saved sessions out of shared folders.
- `pre_tool_hook` must name an `.exe`, `.bat` or `.cmd` file; a shell script won't start.

Windows builds come with v0.4.0 and later.

Or build from a clone:

```bash
make build            # -> bin/metron
make install          # build, then sudo cp to /usr/local/bin
go run ./cmd/metron   # run without building
```

`go install` does not stamp a version, so `metron --version` reports `dev` for those builds.
Released binaries and `make build` both carry the real one.

After installation, run `metron --doctor`. It checks the resolved project and
configuration, required local binaries, Ollama connectivity, the configured model, and
whether that model advertises tool support. It performs no inference and exits non-zero
when the setup is incomplete, so it is also suitable for bootstrap scripts.

Release archives include SPDX SBOMs. The release workflow is also configured to publish GitHub
build-provenance attestations; verify that an attestation is present for a specific release before
using the command below:

```bash
gh attestation verify metron_<version>_<os>_<arch>.tar.gz --repo mdabydeen/metron
```

## Usage

Run metron anywhere inside the repository you want it to work on. It finds the enclosing
git work tree and treats that as the project: tools resolve paths against it, and the ctags
index is written to `<project>/.tags` regardless of which subdirectory you started in.
Outside a repository, the working directory is the project.

```bash
cd ~/code/my-project
metron
```

**The project directory is also a boundary.** Every path a tool touches is resolved and
refused if it lands outside — `view_slice` will not read `~/.ssh/id_rsa`, and `apply_patch`
will not write to `../..`. Symlinks are followed before the check, so a link out of the tree
does not get around it. See [SECURITY.md](SECURITY.md).

### One-shot mode

For scripts and CI, `-p` runs a single request and exits. The answer goes to stdout and
everything else to stderr, so the result is pipeable:

```bash
metron -p "which files define Greet?" 2>/dev/null
```

There is nobody to answer the approval prompt in this mode, so `apply_patch` fails closed:
patches are refused unless you pass `--yes`, and commands unless you pass `--yes-commands`. That
includes `verification_commands`, which are skipped without it. The `auto_approve_*` settings
never bypass this one-shot safeguard.

`--json` prints one object instead of the answer: `ok`, `answer`, `error`, `files_changed`,
`tools`, `checks`, `repair_attempts`, `prompt_tokens` and `generated_tokens`. `files_changed`
covers the edit tools, not files changed by `run_command`. `--events` prints a JSON line for each
tool call as it finishes, `{"type":"tool","data":{...}}`, and ends with a `result` line holding
that same object. A request that fails still prints a result, with exit status 1. A problem at
startup, such as a bad config, is reported on stderr only.

`--version` prints the build stamp; `-h` lists the flags.

**From an editor.** There is a small [VS Code extension](editors/vscode/README.md). For others,
`--input-json` reads the request from stdin, with an optional selection and
diagnostics, and works like `-p` otherwise:

```bash
echo '{"task": "Fix this", "selection": {"path": "a.go", "start_line": 4, "text": "x := 1"},
  "diagnostics": [{"path": "a.go", "line": 4, "message": "x declared and not used"}]}' |
  metron --input-json --json --yes
```

Lines count from 1, and paths may be absolute. A path the tools may not read is refused. In the
result, `diagnostics` lists the `file:line:` messages from the final checks, or from the last
command if there were none.

Type a request at the prompt. Each line is one turn: metron sends it to the model, runs
whatever tools the model asks for (echoing `[executing: <tool>]` as it goes), and prints the
final answer. Conversation history persists across turns within a session, and is written to
disk only if you [save it](#saving-sessions).

To send several lines as one request, such as pasted code, start and end with three quotes:

```
metron > """
... Explain this error:
... a.go:4:2: declared and not used: x
... """
```

At a terminal on macOS or Linux you can also just paste: the lines stay one request, which waits
for Enter. Anywhere else, each pasted line is sent as its own request.

There the usual editing keys work too: arrows, Home, End, Alt-B and Alt-F by word, Ctrl-W, Ctrl-U
and Ctrl-K to delete. The up and down arrows bring back earlier requests. They are forgotten when
metron exits unless you set `save_input_history` in your own config, which keeps the latest 500 in
`.metron/sessions` in the project. `/clear-input-history` deletes them. Ctrl-Z does not suspend
metron while you type.

### Flags

| Flag | Effect |
| --- | --- |
| `-p`, `--prompt` | run one request non-interactively and exit |
| `--yes` | apply patches without asking (required by `-p` to edit files) |
| `--yes-commands` | run allowed commands without asking (required by `-p` to run them) |
| `--input-json` | like `-p`, but read the request from stdin as JSON |
| `--json` | with `-p`, print one JSON object instead of the answer |
| `--events` | with `-p`, print a JSON line for each tool call and for the result |
| `--resume ID` | continue a saved session |
| `--resume-last` | continue the most recent saved session |
| `--model-profile NAME` | use a model from `model_profiles` |
| `--worktree NAME` | work in a separate git worktree, created if needed |
| `--plan` | start in plan mode: the model can read but not edit or run commands |
| `--setup` | choose a server and model, and save them to your own config |
| `--doctor` | check dependencies, Ollama connectivity and model tool support, then exit |
| `--probe-tools` | with `--doctor`, also ask the model to make one test tool call; nothing is executed |
| `--version` | print the version and exit |
| `-h` | list the flags |

### Commands

| Command | Effect |
| --- | --- |
| `/help` | list the commands |
| `/config` | print the effective settings and which file they came from |
| `/reset` | clear the conversation history, keeping the system prompt |
| `/history` | show how many messages and bytes the session is carrying |
| `/model [NAME]` | list the model profiles, or switch to one in a new conversation |
| `/stats`, `/clear-stats` | show totals per model, or delete them |
| `/clear-input-history` | forget the requests the up arrow brings back |
| `/plan` | turn plan mode on or off |
| `/diff` | show the diff since your last commit, and any new files |
| `/undo` | reverse the edits from the last request that made any |
| `/budget` | show the per-turn token limit; `/budget 8000` sets it, `/budget off` removes it |
| `/map` | rebuild the repo map, keeping the conversation |
| `/save`, `/sessions` | save this conversation now; list saved sessions |
| `/delete-session ID`, `/prune-sessions` | delete one session; delete those past the limits |
| `/tags` | rebuild the ctags index — do this after a big refactor |
| `/exit` | quit (also `exit`, `quit`, `/quit`, or Ctrl-D) |

### Your own commands

Save a prompt you use often as `.metron/commands/NAME.md` in the project and run it with `/NAME`.
Words after the name replace `$ARGUMENTS`, or are added at the end if the file has none:

```bash
mkdir -p .metron/commands
echo 'Review $ARGUMENTS for bugs. List each with its line number.' > .metron/commands/review.md
```

`/review agent/loop.go` then sends that prompt. `/help` lists your commands. Built-in names can't be
replaced, and the model can't read or write this folder.

You can commit these files to share them, but metron hides `.metron` from git once it saves a
session or statistics there, so you may need `git add -f`. A repository you cloned can contain
commands too: read one before you run it. It is only a prompt, so edits still need your approval.

### A note on `apply_patch`

metron edits your working tree, but not behind your back: it prints the model's diff and waits
for a `y` before touching anything. Anything else — `n`, a bare Return, or EOF — declines, and
the refusal goes back to the model as text so it explains the change instead of retrying.

Patches are also dry-run through `git apply --check` first and rejected as a whole if they do
not apply cleanly, so a bad patch leaves your files untouched. Even so, **work on a clean branch
and commit before you start**, so `git diff` shows you exactly what the model did.

Set `auto_approve_patches` to `true` to skip the prompt. It does not cover commands, which have
their own `auto_approve_commands`.

### Interrupting a reply

A big local model can spend minutes on one answer. Ctrl-C during a reply cancels that turn and
returns you to the prompt with the session intact; Ctrl-C at an idle prompt quits.

## Configuration

Settings resolve in three layers, each overriding the one before:

```
built-in defaults  <  config file  <  environment variables
```

### Config file

JSON, and every key is optional — anything you leave out keeps its default. metron uses the
first file it finds:

1. `$METRON_CONFIG`, if set (an explicit path short-circuits the search)
2. `<repository-root>/.metron.json` — per-project, found even when metron starts in a subdirectory
3. `$METRON_CONFIG_DIR/.metron/config.json`, else `~/.metron/config.json`

Set `METRON_CONFIG_DIR` to use a specified base directory. This works with both release-archive and Go installations; the config is read at runtime, independent of where the binary is installed.
For example: `METRON_CONFIG_DIR=/srv/metron metron` uses
`/srv/metron/.metron/config.json`.

Copy [`metron.example.json`](metron.example.json) to get started; it lists every key at its
default value.

```bash
cp metron.example.json .metron.json
```

| Key | Default | Meaning |
| --- | --- | --- |
| `provider` | `ollama` | API the endpoint speaks: `ollama`, or `openai` for any OpenAI-compatible server |
| `endpoint` | `http://localhost:11434/api/chat` | chat endpoint, path included |
| `api_key_env` | `""` | name of the environment variable holding the API key; never the key itself |
| `model` | `qwen2.5-coder:32b` | model name to request |
| `timeout_seconds` | `180` | seconds of *silence* before a model call is abandoned |
| `stream` | `true` | print the reply as it is generated |
| `temperature` | `0.1` | sampling temperature |
| `top_p` | `0.95` | nucleus sampling cutoff |
| `num_ctx` | `16384` | context window requested from Ollama |
| `max_output_tokens` | `4096` | maximum tokens Ollama may generate in one model call |
| `think` | `""` | reasoning on models that support it: `off`, `on`, or a level (`low`, `medium`, `high`, `xhigh`); `""` leaves the model's default |
| `max_turns` | `10` | model round-trips allowed in one user turn |
| `compact_threshold_bytes` | `400` | tool output above this size is purged after the turn |
| `max_history_messages` | `60` | messages kept after a turn, excluding the system prompt and repo map |
| `max_prompt_tokens` | `0` | prompt tokens one turn may spend across all its model calls; `0` means no limit |
| `profile` | `"standard"` | starting budgets: `tight`, `standard` or `roomy`; see below |
| `model_profiles` | `{}` | models to switch to by name; see below |
| `system_prompt_extra` | `""` | your own text added to the system prompt |
| `instructions_file` | `"METRON.md"` | the project's conventions; see below |
| `instructions_bytes` | `2000` | how much of that file is sent with every request; `0` turns it off |
| `repo_map_tokens` | `0` | approximate tokens for a project map sent with every request; `0` turns it off |
| `max_tool_output_bytes` | `8000` | most any one tool result may add to the context; the middle is cut first |
| `max_slice_lines` | `120` | widest span `view_slice` will read |
| `max_line_chars` | `500` | longest single line `view_slice` will emit |
| `auto_approve_patches` | `false` | apply patches without showing the diff and asking |
| `auto_approve_commands` | `false` | run allowed commands without asking |
| `search_max_matches` | `10` | total `search_text` results |
| `search_max_per_file` | `2` | `search_text` results per file |
| `list_max_entries` | `60` | paths `list_files` will return |
| `disabled_tools` | `[]` | tool names to withhold from the model entirely |
| `edit_format` | `"diff"` | how edits are expressed: `diff` (`apply_patch`) or `search_replace` (`edit_file`) |
| `excluded_paths` | credential files | globs no tool may read, list, search or edit; see below |
| `allowed_commands` | `[]` | argv prefixes `run_command` may execute; empty withdraws the tool |
| `pre_tool_hook` | `[]` | program that can block a tool call; see below |
| `verification_commands` | `[]` | commands metron runs after a request that changed files; see below |
| `max_repair_attempts` | `1` | times a failed check goes back to the model; `0` only reports it |
| `max_repeated_calls` | `3` | stop once the same tool call has returned the same result this often; `0` turns it off |
| `command_timeout_seconds` | `120` | wall clock one `run_command` gets |
| `max_command_output_bytes` | `4000` | combined output `run_command` returns |

A file that exists but cannot be read or parsed is a startup error, not a silent fallback —
including unknown keys, so a typo like `"modle"` is reported instead of ignored. Values are
validated (positive budgets, `top_p` in `(0, 1]`) before the agent starts.

`max_output_tokens` is sent to Ollama as `num_predict`. This makes every model call finite;
Ollama's own default permits unlimited generation. The limit applies separately to each
round-trip in an agent turn, including replies that request tools.

**Reasoning models.** Many of the newer local models think before they answer, and by default
they do so at their own chosen depth. Thinking tokens count against `max_output_tokens`, so a
model that uses its whole budget reasoning returns no answer. metron reports that as
`model ran out of output tokens before answering` rather than printing a blank reply. The fix
is to raise `max_output_tokens`, or to set `think` to a lower level or `off` for models that
allow it. `think` is sent only when set, so an unset value leaves existing configurations
unchanged. Doctor warns when `think` is set for a model that does not advertise `thinking`.
Reasoning text is discarded and never sent back to the model in later turns.

**Excluded files.** By default no tool will list, search, read or edit `.env`, `.env.*`, `*.pem`,
`*.key`, `credentials.json`, `.ssh/**` or `.aws/**`. Setting `excluded_paths` in your own config
replaces that list, and `[]` turns it off. A pattern without a slash matches any path component,
and `**` matches any number of directories. A project's `.metron.json` cannot change the
list, and yours still applies in a project that has one.
Commands you allow for `run_command` are not covered: they can read whatever you can.

**The default model is probably not yours.** `qwen2.5-coder:32b` is a placeholder; set `model`
to something you have actually pulled and that reports the `tools` capability.

**`timeout_seconds` bounds silence, not total generation time.** It is an idle watchdog: it
resets every time a chunk arrives, so a reply that takes ten minutes but keeps producing tokens
is never cut off, while a genuinely hung server still gives up after 180 seconds. Raise it only
if your hardware needs longer than that to produce the *first* token.

If Ollama reports an error during a stream, metron stops the turn. Text already printed
stays on screen. The agent discards the partial reply and any tool calls it contained.

Setting `stream` to `false` restores the old behaviour — one blocking request, no output until
the reply is complete. The watchdog then covers the whole call, which is where the old
`context deadline exceeded` failure came from, so raise `timeout_seconds` if you turn streaming
off on slow hardware.

### Environment

Two variables override the file, for one-off runs:

| Variable | Overrides |
| --- | --- |
| `OLLAMA_HOST` | `endpoint` |
| `OLLAMA_MODEL` | `model` |
| `METRON_CONFIG` | which config file is read |
| `METRON_CONFIG_DIR` | base directory containing `.metron/config.json` |
| `METRON_ALLOW_PROJECT_COMMANDS` | when `1`/`true`/`yes`, let a project `.metron.json` grant `allowed_commands` and set `verification_commands` |
| `METRON_ALLOW_PROJECT_ENDPOINT` | when `1`/`true`/`yes`, let a project `.metron.json` choose the `provider` and `endpoint` |

```bash
OLLAMA_MODEL=gemma4:12b-mlx metron
```

`/config` inside the REPL prints the result of all of this, so you never have to guess which
layer won.

### Using an OpenAI-compatible server

llama.cpp, LM Studio, vLLM and similar servers work with `"provider": "openai"` and an endpoint
ending in `/chat/completions`:

```json
{
  "provider": "openai",
  "endpoint": "http://localhost:1234/v1/chat/completions",
  "model": "your-model"
}
```

If the server needs a key, put it in an environment variable and name that variable in
`api_key_env`. `num_ctx` is not sent to these servers, so set it to the context size the model was
loaded with. `think`, `OLLAMA_HOST` and `OLLAMA_MODEL` apply only to Ollama. `--doctor` checks that
the model is available, but this API does not say whether it can call tools.

### Budget profiles

`profile` sets the budgets in one go, and any budget you also set in the same file wins. `tight`
suits a small model with a small context window: an 8,192-token context and shorter slices,
searches and history. `roomy` suits a large one: 32,768 tokens, longer slices and a repo map. The
numbers are starting points, not measurements, so adjust them for your model. `/config` shows the
result. `metron.example.json` sets every budget, so if you copied it, delete those lines first.

### Switching models

`model_profiles` names models to switch between, with `--model-profile NAME` at startup or
`/model NAME` in the REPL. `/model` alone lists them.

```json
{
  "model_profiles": {
    "small": { "model": "qwen3:4b", "num_ctx": 8192 },
    "studio": { "model": "coder", "provider": "openai", "endpoint": "http://localhost:1234/v1/chat/completions" }
  }
}
```

A profile can set `model`, `provider`, `endpoint`, `api_key_env`, `num_ctx` and
`max_output_tokens`; the rest comes from your main settings. A profile for another server does not
inherit `api_key_env`, so name one if it needs a key. Switching starts a new conversation.

### Project instructions

If the project root has a `METRON.md`, metron sends it to the model with every request. Keep it to
what the model would otherwise get wrong, such as conventions and where things live. Text over
`instructions_bytes` is cut from the middle. `instructions_file` can name another file, such as
`AGENTS.md`. The file is read at startup, and metron tells you when one is in use.

A repository can ship this file, so treat it like the rest of its code. It can influence what the
model proposes, but not what metron permits. `system_prompt_extra` is for your own text, and a
project's `.metron.json` cannot set it.

### Plan mode

`/plan`, or `--plan` at startup, makes a session read-only: the edit tools and `run_command` are
withdrawn, and the model is told to describe the change instead. Turn it off with `/plan` and the
conversation carries on, so you can agree on a plan and then ask for it. It overrides `--yes`.

A small model may keep refusing after plan mode ends because it copies its earlier replies. If so,
`/reset` and ask again.

### Checking edits

With `verification_commands`, metron runs your checks itself after a request that edited files,
instead of relying on the model to do it:

```json
{ "allowed_commands": ["go test", "go vet"], "verification_commands": ["go vet ./...", "go test ./..."] }
```

If a check fails, its output goes back to the model for one repair attempt (`max_repair_attempts`).
If it still fails, the request ends with an error, and `metron -p` exits with status 1. The edits
stay in place; `/undo` reverses them. Each check must be covered by `allowed_commands` and asks for
approval like any other command. A check you decline is skipped.

### Blocking tool calls

`pre_tool_hook` names a program that metron runs before every tool call the model makes. Give its
full path, then any arguments:

```json
{ "pre_tool_hook": ["/Users/you/bin/metron-hook"] }
```

It gets the call on stdin as `{"tool": "edit_file", "args": {"path": "go.mod", ...}}`. Exit status
0 allows it. Anything else blocks it, and what the program printed tells the model why:

```bash
#!/bin/sh
if grep -q 'go\.mod'; then echo "go.mod is managed by hand"; exit 1; fi
```

A hook that is missing, fails or takes over 10 seconds blocks the call too. Edits and commands it
allows still need your approval. The hook always comes from your own config, even in a project
that has its own. It doesn't see `verification_commands`, which metron runs itself.

### Undoing edits

`/undo` puts back every file the last request's edits changed, including your own uncommitted work
from before it. Repeat it to go further back, up to 10 requests. If a file has changed since, or
changed outside metron during the request, nothing is undone. It covers `apply_patch` and
`edit_file`, not files changed by `run_command`, and it is forgotten when metron exits.

### Working in a separate worktree

`metron --worktree fix-login` keeps the model's edits out of your checkout. It works in
`.metron/worktrees/fix-login`, a git worktree on branch `metron/fix-login` that starts from your
last commit, so uncommitted changes are not in it. Use the same name to return to it. metron never
commits, merges or deletes it; when you are done:

```bash
git -C .metron/worktrees/fix-login diff          # or /diff in metron; then commit there
git merge metron/fix-login                       # bring the commits over
git worktree remove .metron/worktrees/fix-login  # clean up
```

It separates files, not permissions: an allowed command can still reach outside it.

### Saving sessions

With `"save_sessions": true`, each conversation is written to `.metron/sessions` after every turn.
`/save` writes the current one without the setting. Continue one with `--resume ID` or
`--resume-last`.

Saved files hold what you and the model wrote, which can include code the model quoted. Tool
results and edits are left out, so a resumed session reads files again. metron warns if the code
has changed since, and refuses a session from another project. Files are readable only by you and
ignored by git.

`session_max_bytes` (4 MiB), `session_max_count` (50) and `session_max_age_days` (30) limit what is
kept. Older sessions are deleted after each save.

### Statistics

With `save_stats` on, metron records each request's model, duration, token counts, whether it
completed and whether your checks passed. It never records prompts, paths or answers. `/stats`
shows totals per model and `/clear-stats` deletes them. They stay in `.metron/sessions` in the
project, and the oldest are dropped past 1 MiB.

### Trusting a project's config

The per-project `<repository-root>/.metron.json` is untrusted: a repository can ship one,
and so it could be used to turn metron loose. It may tune budgets and the model, but it
**cannot** enable `auto_approve_patches` or `auto_approve_commands`, grant `allowed_commands`, set `verification_commands`, or move the model off
the machine via `provider` or `endpoint`, name an `api_key_env`, set `system_prompt_extra` or `model_profiles`, set or remove `pre_tool_hook`, or turn on `save_sessions`, `save_stats` or `save_input_history`. A project file that asks for any of these is ignored with a
warning on stderr at startup and under `--doctor`. To let a specific project's
`allowed_commands` (or a non-local `endpoint`) through for a run, set
`METRON_ALLOW_PROJECT_COMMANDS` and/or `METRON_ALLOW_PROJECT_ENDPOINT`:

```bash
METRON_ALLOW_PROJECT_COMMANDS=1 METRON_ALLOW_PROJECT_ENDPOINT=1 metron
```

Your own config -- `~/.metron/config.json`, or the file `METRON_CONFIG` names -- is trusted
and may set either, as may the `OLLAMA_HOST` and `OLLAMA_MODEL` overrides. See
[SECURITY.md](SECURITY.md) for the full threat model, including the residual risks metron
does not close.

### Which tools get offered

metron only advertises tools that can actually run. A missing ripgrep withdraws `list_files`
and `search_text`; a missing or BSD `ctags` withdraws `find_symbol` unless the project has Go
source or an existing `.tags`; running outside a git repository
withdraws `apply_patch`; an empty `allowed_commands` withdraws `run_command`. The two edit
tools are alternatives, so `edit_format` selects one and withdraws the other.
`disabled_tools` withdraws whatever you name, and an unknown name there is a startup error
rather than a silent no-op.

This is a budget, not just tidiness. **Tool schemas are sent with every single request**, so
an unusable tool is a tax on every turn — and naming it in the system prompt invites the
model to call it and waste a turn finding out. `/config` reports both the set and its cost:

```
tools: list_files, find_symbol, search_text, view_slice, apply_patch (1150 schema bytes, ~287 tokens per request)
```

On a Mac with no ripgrep and the system ctags, that same line reads:

```
tools: view_slice, apply_patch (493 schema bytes, ~123 tokens per request)
```

If the model calls a tool that was not advertised, the call is refused before it runs, with a
message telling it not to retry.

## The tools

Seven tools, all methods on the `tools.Env` that holds the project root, the budgets, the
command allowlist and the edit format. Five are always on offer; the two edit tools are
alternatives and `edit_format` picks one. This is the complete surface the model has for
touching your code.

### `list_files(pattern)`

Answers "what is here?" — the question the other four tools all assume you already know the
answer to. Runs `rg --files`, optionally narrowed by a glob (`internal/**/*.go`), capped at
`list_max_entries` with a `[truncated to N entries; narrow with a glob]` line.

Because it goes through ripgrep it honours `.gitignore` for free, so build output and vendored
trees never reach the model's context.

### `find_symbol(symbol)`

Answers "where is this defined?" from a ctags index. Builds `.tags` lazily on first use
(`ctags -R`, excluding `.git`, `.metron`, `vendor` and `excluded_paths`) and reuses it
afterwards. Without Universal Ctags, Go projects use a built-in parser instead, which reads the
source on each call and writes no index. Names must match exactly, and at most 20 matches
are returned.

```
Greet [func] -> greet.go:3-5
Greet [type] -> internal/other/dup.go:9
```

The index is **not** refreshed automatically. Run `/tags` after a large refactor.

### `search_text(pattern, path, glob, literal)`

Only `pattern` is required. `path` limits the search to a file or directory, `glob` to matching
files, and `literal` turns off regular expressions.

A deliberately crippled ripgrep: `rg -n --max-count=<per-file> <pattern> .`, with the overall
result count capped afterwards. Both caps matter, and only one of them can be delegated:
ripgrep's `-m` and `--max-count` are *the same flag* and it is **per file**, so the total
budget is applied by metron itself. Over-budget output is truncated with a
`[truncated to N matches; narrow the pattern]` line so the model knows it is not seeing
everything. A clean miss returns `No matches found.`; a bad regex or a missing `rg` comes back
as an error the model can read and react to.

### `view_slice(path, start, end)`

Reads one line range from one file, numbered `%5d | ` (that delimiter is also the marker
history compaction looks for later). Ranges wider than `max_slice_lines` are refused, as are
inverted ranges. A range running past EOF is silently clamped.

### `apply_patch(diff)`

Applies a unified diff via `git apply --check -` followed by `git apply -`, both fed over
stdin. Patch failures are returned as *text*, not Go errors, so the model sees git's own
complaint and can correct the diff itself. Only a missing `git` binary surfaces as a real
error, since that is an environment fault rather than a bad patch.

### `edit_file(path, search, replace)`

The alternative to `apply_patch`, selected with `"edit_format": "search_replace"`.

Unified diffs ask a model for the two things it is worst at: exact line numbers and correct
hunk headers. A small model reads a slice, counts wrong, produces a diff `git apply` rejects,
and then spends the rest of the turn budget adjusting numbers. `edit_file` asks it instead to
quote the lines it already read.

```
edit_file(path="tools/slice.go",
          search="\tif end-start > maxLines {",
          replace="\tif end-start >= maxLines {")
```

The quote is located by matching, so it must occur **exactly once** — two matches is an error
telling the model to quote more context, never a guess. Whitespace must match too. Library
callers can set `Env.AllowFuzzyEdits` to ignore trailing whitespace, then indentation.

If the file changes while you are reviewing the edit, the edit is refused. Files over 8 MiB
are refused.

An empty `replace` deletes the matched lines; an empty `search` creates the file. **You still
approve a unified diff** — the format exists to make the model's job easier, not yours.

It also needs no `git`, so on a machine without it this is the only working edit path.

### `run_command(command)`

Runs one command in the project and returns its exit status and output, so the model can
check its own work instead of asserting it. **Off by default** — with no `allowed_commands`
set, the tool is not offered at all.

There is no shell. The command is split on whitespace and executed directly, so `;`, `&&`,
`|`, redirection and globs are never interpreted; they arrive as literal arguments and the
program rejects them. The allowlist matches whole argv tokens, so `"go test"` permits
`go test ./...` and refuses `go tool`, `gotcha test` and `env go test`.

Each run is asked about at the prompt, killed with its whole process group at
`command_timeout_seconds`, and clipped to `max_command_output_bytes` — keeping the head and
the tail, since that is where a compiler puts the offending file and the summary.

A non-zero exit is data, not an error: "the tests still fail" is exactly what the model
asked to find out.

```json
{ "allowed_commands": ["go test", "go build", "go vet"] }
```

Choose these entries with the care you would give a sudoers file. `"go"` permits
`go run ./anything` and `go generate` directives supplied by the repository; `"make"` permits
whatever its Makefile recipes do. Allowed commands also inherit the full process environment,
including exported credentials such as `GITHUB_TOKEN` and `AWS_*` variables. See
[SECURITY.md](SECURITY.md).

`list_files` follows `.gitignore`, but `view_slice` reads a named path directly, so it can still
read a gitignored file when the model knows its name, unless `excluded_paths` covers it. Path confinement
resolves and checks a path before using it; a concurrent symlink swap leaves a residual
time-of-check-to-time-of-use risk, as described in [SECURITY.md](SECURITY.md).

## Architecture

![Metron routes prompts from the CLI to the agent, which calls the model and runs approved tools against the project.](docs/architecture.png)

[View full size](docs/architecture.png) · [Editable draw.io source](docs/architecture.drawio)

```
cmd/metron/main.go   REPL and commands. No conversation state lives here.
internal/config      Settings: defaults, JSON file, environment, validation.
internal/session     Saved conversations.
internal/repomap     The ranked project map behind repo_map_tokens.
llm                  Provider-neutral types shared by the agent and the client.
ollama               HTTP client for Ollama's /api/chat.
openai               HTTP client for OpenAI-compatible chat completions.
agent                The agent loop, the system prompt, tool schemas, compaction.
tools                The six tools, the project confinement, the dependency check.
```

Packages outside `internal/` can be imported, but their API is not stable before v1.0.0, so
pin an exact version.

Seams are interfaces, so each layer can be driven in isolation: `agent.New` takes a `Chatter`
(the one-method subset of `*ollama.Client`), and `run` takes a `stepper` plus a scanner and an
`io.Writer` instead of touching stdin directly.

### The loop

`Agent.Step` appends the user message, then iterates at most `max_turns` times:

1. Call the model with the full history and the schemas for the tools available in this session.
2. Append the reply to history.
3. If the reply has no tool calls, compact the history and return the reply — done.
4. Otherwise run every tool call in the reply, appending each result as a `role: "tool"`
   message, and go back to step 1.

Exceeding the limit returns a `max turns exceeded` error. Unknown tool names and tool failures
are appended to history *as strings* rather than raised as Go errors: the model sees its own
mistakes and gets a chance to recover.

### Measuring the budget

After every reply metron prints what the turn cost:

```
[1240 prompt / 89 generated tokens · 3 tool calls]
```

The counts come from Ollama's own `prompt_eval_count` and `eval_count`. Once the prompt passes
80% of `num_ctx` a warning follows it, since that is the point at which the next turn starts
losing room rather than merely using it. `/history` shows what the session is carrying and
`/reset` clears it.

### Context compaction

`compactContext` runs once per `Step`, when the turn ends. Any `tool` message longer than `compact_threshold_bytes` that contains
the `view_slice` delimiter (`" | "`) is replaced with:

```
[greet.go:1-80 redacted to save context]
```

The model still saw the full slice while it was working; it just does not carry it into the
next user turn. `search_text` and `find_symbol` output is left alone — it is already bounded
and small.

The same thing happens mid-turn when the next request would not fit `num_ctx`, or would pass
`max_prompt_tokens`. metron first redacts slices the model has already used, then drops the
conversation before the current request. If it still does not fit, the turn stops with an error.
Sizes are estimates, corrected by the counts the server reports. Room for the reply
(`max_output_tokens`, at most half of `num_ctx`) is kept free.

### Adding a tool

Keep new tools narrow and output-bounded — that constraint is the entire point of this
codebase. Three edits:

1. Implement it in `tools` as a plain function returning `(string, error)`.
2. Add its JSON schema to the package-level `toolDefs` map in `agent/tooldefs.go`.
3. Add a `case` for it in `Agent.dispatch`.

Then extend `TestDispatchRoutesToolsAndReportsErrors` and `TestStepAdvertisesEveryTool`.

## Testing

Three tiers, in increasing order of what they need from the world.

### 1. Hermetic (default)

```bash
make test     # go test ./...
make race     # go test -race
make cover    # coverage profile + total
make vet      # go vet ./...
make check    # all of the above
```

**100% statement coverage** across all five packages, race-clean, and no external services:

- **Ollama** is replaced by `httptest` servers that assert on the outgoing request body and
  return scripted replies, including tool calls.
- **`rg` and `ctags`** are replaced by executable shell-script shims written into a temp
  directory that becomes the entire `PATH` (see `tools/helpers_test.go`). An empty
  shim directory is how the "binary not installed" branches get exercised.
- **git** is used for real, in throwaway repositories under `t.TempDir()`; those tests skip
  themselves if git is missing.
- Every test that touches the filesystem runs in its own `t.TempDir()` via `t.Chdir`.

`e2e_test.go` ties it together: a scripted fake Ollama drives the *real* HTTP client, agent
loop, and tools through a `find_symbol` → `view_slice` → `apply_patch` session against a real
temporary git repository, and asserts the file on disk actually changed.

### 2. Docker (real binaries)

Shims prove metron calls ripgrep correctly; they cannot prove ripgrep *behaves* the way metron
assumes. The `integration` build tag closes that gap by running the tools against the real
thing, and the image exists because many developer machines cannot — macOS ships BSD ctags and
no ripgrep at all.

```bash
make docker-test    # full suite + integration tests
make docker-race    # ... with the race detector
make docker-cover   # ... with a coverage total
```

The image ([`Dockerfile.test`](Dockerfile.test)) is `golang:1.27-alpine` plus ripgrep,
Universal Ctags, git and a C toolchain, and it runs the tests **unprivileged on purpose**:
several cases assert on permission failures, which root would bypass and silently skip.
`docker-compose.yml` exposes the same three runs as services.

This tier earns its keep. It is what caught the search budget being unenforced: `-m` and
`--max-count` are the same ripgrep flag, so the original `--max-count=2 -m 10` collapsed to
"10 matches per file, no total cap" — the opposite of the advertised budget. No shim would
ever have noticed.

> If `docker pull` hangs on your machine with `error getting credentials`, the Docker
> credential helper is the problem, not the image:
> `DOCKER_CONFIG=$(mktemp -d) docker pull golang:1.27-alpine` does an anonymous pull.

### 3. Live (real model)

```bash
make test-live                                   # smallest tool-capable model installed
METRON_TEST_MODEL=gemma4:12b-mlx make test-live  # pin one
METRON_TEST_TIMEOUT_SECONDS=1800 make test-live  # slower hardware
```

Talks to your actual Ollama server. It discovers a tool-capable model from `/api/tags` rather
than assuming the default is installed, and skips cleanly if the server is unreachable or no
such model exists. It checks that a real model round-trips, that it actually drives the tools
instead of answering from imagination, and that a patch session edits a real file.

Because model behaviour is not deterministic, the patch test reports a model that fails to
produce a valid diff as a **skip with the transcript**, not a failure — the agent loop
breaking is a failure; a small model writing a bad diff is a fact about the model.

Observed on a 12B local model (`gemma4:12b-mlx`), with neither ripgrep nor Universal Ctags
installed, so only `view_slice` and `apply_patch` were actually usable:

```
[executing: find_symbol] [executing: search_text] [executing: find_symbol]
[executing: view_slice]  [executing: view_slice]  [executing: apply_patch]
reply: Changed "hello" to "hola" in `greeter.go`.
--- PASS: TestLivePatchWorkflow (9.45s)
```

That run is also why tool failures are phrased at the model rather than at you. With the
earlier bare `Error: ripgrep error:`, the same model retried `search_text` **eight times** and
exhausted the turn budget without editing anything. Told plainly that the tool is unavailable
and not to retry, it tried once, fell back to `view_slice`, and finished the job.

### Measuring models

```bash
make bench METRON_BENCH_MODELS=qwen2.5-coder:7b
```

This gives a model ten small jobs, such as renaming a function or changing one line of a 3,500-line
file, three times each with both edit tools. It prints how often each passed, with the median
tokens, tool calls and seconds. A script judges the resulting project, never the model's answer.

| Variable | Default | Meaning |
| --- | --- | --- |
| `METRON_BENCH_MODELS` | none | models to measure, separated by commas |
| `METRON_BENCH_RUNS` | `3` | runs per task |
| `METRON_BENCH_FORMATS` | `search_replace,diff` | values of `edit_format` to compare |
| `METRON_BENCH_MAPS` | `0` | values of `repo_map_tokens` to compare |
| `METRON_BENCH_TASKS` | all | task names from `bench/tasks` |

Everything else stays at metron's defaults. The normal test suite checks each judge: it must
reject the untouched project and accept a correct answer.

## Limitations

- No built-in fallback if `rg` is missing, or if a compatible `ctags` is missing on a project
  without Go source; the affected tools are withheld and the startup check warns you.
- `.tags` is built once and never invalidated automatically — use `/tags`.
- Conversation history is lost when you exit, unless `save_sessions` is on or you use `/save`.
- Command execution must be explicitly allowlisted, so the default configuration cannot run
  tests after an edit.

See the [project maturity audit and roadmap](PROJECT_AUDIT.md) for prioritized gaps, and
[CHANGELOG.md](CHANGELOG.md) for what has landed.

## Evaluate the boundary with a team

If your team is reviewing how an AI-assisted change should be authorised, the public
[Stopline team evaluation guide](https://github.com/mdabydeen/stopline/blob/main/docs/team-evaluation-guide.md)
walks through one allow, ask, or block decision with explicit evidence and recovery ownership.
The free [AI-assisted code review kit](https://michaeldabydeen.com/resources/review-kit.zip)
provides a separate exercise, worked answer, worksheet, and facilitator guide. Teams that want
facilitated discussion can read the proposed [private workshop scope](https://michaeldabydeen.com/workshops/ai-assisted-code-review).
These are evaluation and teaching resources; they do not establish Metron production readiness,
support, or certification.

## Community feedback

Metron is early, and compatibility depends on the local model and environment. Use the public
[Q&A discussion](https://github.com/mdabydeen/metron/discussions/21) to share the model,
hardware, `metron --doctor` result, task, and any tool or patch-approval issue you observed.

As one maintainer smoke check, `gemma4:12b-mlx` on macOS arm64 with a local Ollama server
returned `doctor: ready` after Universal Ctags was placed first on `PATH`. A no-write
`list_files` request then confirmed that the repository-root `README.md` existed. This is one
setup and one task; it does not establish general compatibility, performance, support, or
production readiness.

Please report reproducible defects through [GitHub Issues](https://github.com/mdabydeen/metron/issues)
and security concerns through [SECURITY.md](SECURITY.md).

## Contributing

Bug reports and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first:
metron is small on purpose, and the constraints there are what a PR is judged against.
Participation is governed by the [Code of Conduct](CODE_OF_CONDUCT.md).

Security issues go through [SECURITY.md](SECURITY.md), not the public tracker. That file
also documents what metron actually does to your working tree, which is worth reading
before you point it at a repository.

## License

[Apache-2.0](LICENSE). Copyright 2026 Mike Dabydeen.
