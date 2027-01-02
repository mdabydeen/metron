# Changelog

All notable changes to metron are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). While metron
is pre-1.0, the minor version is bumped for breaking changes to configuration or CLI flags.

## [Unreleased]

### Added

- A runtime architecture diagram in the README with editable draw.io source.
- An npm package, `@mdabydeen/metron`, with the released binaries.

## [0.4.0] — 2027-01-01

### Security

- `view_slice` and both edit tools refuse paths inside `.git` and `.metron`. Git runs commands
  named in `.git/config`, so a write there would be code execution that no diff shows.
- `excluded_paths` keeps files away from every tool except `run_command`. It covers common
  credential files by default, including `.env.*`, so `.env.example` is hidden too. A project
  file cannot change it, and your own list still applies in a project that has a config file.

### Changed

- **Breaking:** `--yes` and `auto_approve_patches` no longer let commands run without asking. They
  were documented as covering patches only. Use `--yes-commands` or `auto_approve_commands` for
  commands; a project file cannot set the latter.
- A request that would not fit `num_ctx` now drops old context first, and stops with an error if
  it still does not fit. Before, the server could cut the prompt without saying so.
- The model is told when earlier messages were dropped, and which file slices were redacted.
- `max_tool_output_bytes` (default 8000) caps every tool result, and `search_text` clips long
  lines. A 120-line slice of wide lines can now be cut in the middle.
- `view_slice` results start with the file and range, and say so when the range is past the end
  of the file. Ranges must start at line 1 or later.
- `run_command` refuses a command containing a newline.
- The `agent`, `tools` and `ollama` packages moved out of `internal/` and can be imported.
  The types they share moved from `ollama` to a new `llm` package. The API is not stable
  before v1.0.0.

### Added

- `edit_file`, an edit format that needs no line numbers, selected with
  `"edit_format": "search_replace"`. The model quotes the lines to replace, and the quote
  must match exactly once; no match or several matches is an error, never a guess. You still
  approve a unified diff, and the edit is refused if the file changes while you review it.
  It needs no git. The default stays `diff`, and only the selected edit tool is advertised.
- `search_text` can be limited to a `path` or `glob`, and can match `literal` text.
- `find_symbol` works on Go projects without Universal Ctags, using a built-in parser. This
  covers a stock Mac, where the system `ctags` is the wrong kind. Startup says when the
  built-in index is in use, since it covers Go only.
- `find_symbol` reports where a definition ends as well as where it starts, and stops at 20
  matches.
- A `METRON.md` in the project root is sent to the model as project conventions, up to
  `instructions_bytes`. metron says at startup when one is in use.
- `system_prompt_extra` adds your own text to the system prompt. A project file cannot set it.
- `repo_map_tokens` gives the model a map of the project at the start of a session: the files
  with the most recent commits first, with their Go symbols. Excluded files are left out, and
  `/map` rebuilds it. Off by default, since it is paid for on every request.
- `verification_commands` runs your checks after a request that edited files. A failure goes back
  to the model for `max_repair_attempts` tries, 1 by default. A project file cannot set it without
  the `METRON_ALLOW_PROJECT_COMMANDS` opt-in.
- `--json` and `--events` make `-p` print its result, tool calls, checks and changed files as JSON.
- `--doctor --probe-tools` asks the model to make one test tool call. Some models advertise tool
  support but write their calls as text, which `--doctor` alone cannot see.
- `model_profiles` names other models to use, with `--model-profile NAME` or `/model NAME`. A
  project file cannot set it.
- `save_stats` records what each request cost and how it ended, without any content, and `/stats`
  shows totals per model. Off by default, and a project file cannot turn it on.
- `--worktree NAME` works in a separate git worktree on its own branch, so edits stay out of your
  checkout.
- `--setup` asks for a server and model and saves them to your own config.
- `profile` sets all the budgets at once: `tight`, `standard` or `roomy`.
- A request stops once the model has made the same tool call and got the same result three times
  (`max_repeated_calls`), instead of spending the rest of its turns on it.
- `--input-json` takes a request from an editor on stdin, with the selected text and diagnostics,
  and JSON results list the problems the final checks reported.
- Plan mode, with `/plan` or `--plan`: the model can read but not edit or run commands.
- Your own slash commands, from `.metron/commands/NAME.md`.
- `pre_tool_hook` names a program of yours that can block any tool call.
- Windows builds, with Windows checks in CI. A command that times out there now takes its child
  processes with it.
- `make bench` measures how well a model completes ten small editing tasks through metron.
- A VS Code extension in `editors/vscode` runs metron on the selected code.
- A request can have several lines: start and end it with `"""`.
- Arrow keys, pasting several lines and earlier requests at the prompt, on macOS and Linux.
  `save_input_history` keeps the requests between sessions, and `/clear-input-history` deletes them.
- `/diff` shows what has changed since your last commit.
- `/undo` reverses the edits from the last request that made any. It never overwrites a file that
  changed since.
- Conversations can be saved and continued: `save_sessions`, `/save`, `/sessions`, `--resume ID`
  and `--resume-last`. Off by default, and a project file cannot turn it on. Saved files leave
  out tool results.
- `"provider": "openai"` connects to any OpenAI-compatible server, such as llama.cpp, LM Studio
  or vLLM. `api_key_env` names the environment variable holding the key. A project file cannot
  choose the provider without your opt-in, and can never name a key.
- `max_prompt_tokens` limits the prompt tokens one turn may spend, and `/budget` shows or
  changes it. Off by default.

### Fixed

- Edits keep a file's line endings. `edit_file` could not match anything in a CRLF file.
  `apply_patch` rejected patches to one or, with git's `core.autocrlf` on, rewrote every line of an
  LF file.
- Extreme line numbers could overflow the `view_slice` limit and return a whole file.
- `run_command` could hang past its timeout if a background process kept the output open.
- `metron -p ... --yes` printed tool progress on stdout, mixed with the answer. It now goes to
  stderr.
- `apply_patch` drops the symbol index, so `find_symbol` no longer reports old line numbers after
  a patch.
- `apply_patch` accepts a patch without a final newline.
- `apply_patch` checks the paths git will write, not only the ones in the patch headers.
- `find_symbol` reported every kind as `sym` with real Universal Ctags output.
- The ctags index no longer follows symlinks out of the project.

## [0.3.0] — 2027-01-01

### Security

- A project `.metron.json` may no longer move the model off the machine: a
  non-default `endpoint` (a data-exfiltration and remote-control channel) is
  stripped back to the built-in default unless the operator opts in with the
  `METRON_ALLOW_PROJECT_ENDPOINT` environment variable. An operator's own
  `OLLAMA_HOST` override is always honoured.
- The minimum Go version is 1.26.12. Released binaries were built with 1.26.6, whose standard
  library has 14 known vulnerabilities in code metron calls, mostly in `net/http`.

### Added

- A `think` setting controls reasoning on models that support it: `off`, `on`, or a
  level (`low`, `medium`, `high`, `xhigh`). Unset, it is not sent and the model's own
  default applies, so existing configurations behave as before.
- A reply that stops at `max_output_tokens` with no answer and no tool call is reported
  as an error instead of an empty answer. Reasoning models can spend the whole budget
  thinking, which previously produced a blank reply.
- `--doctor` warns when `think` is set for a model that does not advertise `thinking`.

### Fixed

- A streamed Ollama error now stops the turn before the agent can act on tool calls
  from the partial reply.

## [0.2.0] — 2026-10-24

### Added

- A project `.metron.json` may no longer raise the operator's privileges. It may
  tune budgets and the model but may not enable `auto_approve_patches` or grant
  `allowed_commands`; a file that asks for either is ignored with a warning on
  stderr at startup and under `--doctor`. The operator can opt a project in with the
  `METRON_ALLOW_PROJECT_COMMANDS` environment variable.
- `apply_patch` validates every header form a unified diff carries -- `diff --git`,
  `rename`, and `copy` in addition to `---`/`+++` -- so no path can slip past the
  project-boundary check by using a form it did not parse.
- The Ollama client revalidates every redirect the way it validates the configured
  endpoint: a hop to a different host or scheme, including an HTTPS-to-HTTP downgrade,
  is refused, so a redirect cannot send the conversation somewhere the operator did
  not choose.

### Changed

- One-shot mode (`-p`/`--prompt`) is now fail-closed: without `--yes` patches are
  refused regardless of config, so `auto_approve_patches` in a project file can no
  longer apply patches unattended. `--yes` remains the scripted override, and a
  config may still auto-approve patches in the interactive session where an operator
  is present to be told about it.
- `SECURITY.md` and the README document the residual risks metron does not close:
  a project config is untrusted, an allowed command runs with the full user
  environment including any exported credentials, `view_slice` reads gitignored
  files by name even though `list_files` hides them, and the project-boundary check
  is not atomic against a swapped symlink.

- `metron --doctor` performs a side-effect-free readiness check of configuration,
  local tool dependencies, Ollama connectivity, and model tool support.
- `max_output_tokens` bounds each model generation (Ollama `num_predict`) instead of
  relying on Ollama's unlimited default.
- Security automation now runs CodeQL, Go vulnerability scanning, and pull-request
  dependency review. Releases include SPDX SBOMs and GitHub provenance attestations.
- The minimum Go version is 1.26.6, incorporating standard-library security fixes that are
  part of every statically linked metron binary.
- `go install github.com/mdabydeen/metron/cmd/metron@latest` now works: the module has a
  resolvable path and the command lives under `cmd/metron`.
- Apache-2.0 license, contributor guide, security policy and code of conduct.
- Prebuilt binaries for macOS and Linux on amd64 and arm64, published on tag as release
  archives with checksums and SPDX SBOMs.
- CI enforces the project's two standing invariants: 100% statement coverage, and a
  hermetic default test suite.
- Tools are confined to the project directory. Every path is resolved against the enclosing
  git work tree (or the working directory outside one) and refused if it lands outside,
  symlinks included, for files being created as well as read.
- metron can be started from any subdirectory of a project. Tools act on the project root
  rather than the process working directory, and `.tags` is written there.
- Only tools that can actually run are advertised to the model. A missing ripgrep withdraws
  `list_files` and `search_text`, a BSD `ctags` withdraws `find_symbol`, and running outside
  a git repository withdraws `apply_patch`. Their schemas are then not sent at all, and the
  system prompt stops naming them — on a stock Mac that is ~164 fewer prompt tokens on every
  request. A call to an unadvertised tool is refused before it runs.
- `run_command` runs one permitted command in the project and returns its exit status and
  output, so the agent can check its own edit rather than assert it worked. It is off by
  default: with no `allowed_commands` set the tool is not advertised and its schema is not
  sent. There is no shell -- the command is split on whitespace and executed directly, so
  shell metacharacters are inert -- the allowlist matches whole argv tokens, each run is
  approved at the prompt, and the whole process group is killed at the timeout so a spawned
  test binary cannot outlive it. Output is clipped keeping both ends.
- `Approve` now takes the kind of effect as well as the preview, so the prompt can ask
  "Run this command?" rather than "Apply this patch?" for something that is not a patch.
- `disabled_tools` withholds tools by name. An unknown name is a startup error, since a typo
  would otherwise leave the tool enabled.
- `/config` reports the advertised tool set and the size of its schemas, because that cost is
  paid on every request rather than only on the turns that use a tool.

### Changed

- `main.go` moved to `cmd/metron/main.go`. Build with `go build ./cmd/metron` rather than
  `go build main.go`; `make build` is unchanged.
- `agent.Options` carries a `tools.Env` — the project root plus the tool budgets — in place
  of its five separate budget fields. The tools are methods on that `Env`.

### Fixed

- Starting metron in a repository subdirectory now loads `.metron.json` from the
  repository root, matching the project root used by every tool.
- Live-model tests now construct the agent after entering their throwaway repository, so
  tool calls inspect and patch the fixture instead of metron's own checkout.
- `search_text` no longer lets a pattern beginning with a dash be parsed by ripgrep as a
  flag. A search for `--files` listed every file in the repository and applied no match
  budget at all; the pattern now follows a `--` separator. `list_files` passes its glob as
  `--glob=<pattern>` for the same reason.

## [0.1.0] — 2026-09-27

First tagged release. Everything below was developed before the changelog existed.

### Added

- REPL with `/help`, `/config`, `/reset`, `/history`, `/tags` and `/exit`.
- Five budgeted tools: `list_files`, `find_symbol`, `search_text`, `view_slice` and
  `apply_patch`.
- Per-turn token accounting, with a warning when the prompt approaches `num_ctx`.
- History compaction: large file slices are purged once a turn completes, and history is
  trimmed to a message budget.
- Configuration via `.metron.json`, `~/.metron/config.json` (or
  `$METRON_CONFIG_DIR/.metron/config.json`) or `METRON_CONFIG`, overridden by
  `OLLAMA_HOST` and `OLLAMA_MODEL`.
- Startup preflight naming any missing dependency and the tool it disables, including the
  BSD-versus-Universal ctags distinction.
- One-shot mode (`-p`) that prints only the answer on stdout, failing closed on patches
  unless `--yes` is given.
- Streaming replies, with an idle watchdog that bounds silence rather than total generation
  time, and Ctrl-C cancellation of a turn in progress.

[Unreleased]: https://github.com/mdabydeen/metron/compare/v0.4.0...main
[0.4.0]: https://github.com/mdabydeen/metron/releases/tag/v0.4.0
[0.3.0]: https://github.com/mdabydeen/metron/releases/tag/v0.3.0
[0.2.0]: https://github.com/mdabydeen/metron/releases/tag/v0.2.0
[0.1.0]: https://github.com/mdabydeen/metron/releases/tag/v0.1.0
