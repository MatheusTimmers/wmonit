# Claude Code integration surface, community supervisors, and attention design for "bode"

Research date: 2026-12-22. Official docs read in full from code.claude.com (markdown versions); they reference Claude Code versions up to ~v2.1.34x. Version requirements below are quoted from the docs. GitHub API access was blocked from this session; community tool data comes from raw README files (fetched via raw.githubusercontent.com), so star counts and last-commit dates are NOT included. learn.microsoft.com was blocked by the network; Windows toast facts come from search-result snippets of Microsoft docs and are marked as such.

## 1. Hooks: exact events, payloads, configuration, and which ones replace screen-scraping

### Takeaway
Claude Code now exposes a hook event for almost every state bode currently infers from the screen: `PermissionRequest` (fires immediately when a permission dialog is about to show), `Notification` with typed `notification_type` (`permission_prompt`, `idle_prompt`, `quota_auto_resume_*`, `elicitation_dialog`, ...), `Stop` (turn finished, with `last_assistant_message`), `StopFailure` (API error typed as `rate_limit`, `billing_error`, ...), `Interrupt`, `SessionStart`/`SessionEnd`. Hooks can be injected per-session with `--settings <file-or-inline-json>` and can deliver JSON to bode either via a `command` hook (stdin JSON) or an `http` hook (POST to a URL), so bode's wrapper can add a hook set without touching the user's settings files.

### Cited Findings

**Full event list (as of late 2026)** — [Hooks reference](https://code.claude.com/docs/en/hooks)
- `SessionStart`, `Setup`, `UserPromptSubmit`, `UserPromptExpansion`, `PreSkillShellCommand`, `PreToolUse`, `PermissionRequest`, `PermissionDenied`, `PostToolUse`, `PostToolUseFailure`, `PostToolBatch`, `Notification`, `MessageDisplay`, `SubagentStart`, `SubagentStop`, `TaskCreated`, `TaskCompleted`, `Stop`, `StopFailure`, `Interrupt`, `TeammateIdle`, `InstructionsLoaded`, `ConfigChange`, `CwdChanged`, `DirectoryAdded`, `FileChanged`, `WorktreeCreate`, `WorktreeRemove`, `PreCompact`, `PostCompact`, `PreModelSwitch`, `PostModelSwitch`, `Elicitation`, `ElicitationResult`, `SessionEnd` — [Hooks](https://code.claude.com/docs/en/hooks)

**Common input fields (JSON on stdin for command hooks, POST body for http hooks)**: `session_id`, `prompt_id`, `transcript_path`, `cwd`, `scratchpad_dir`, `permission_mode` (`default|plan|acceptEdits|auto|dontAsk|bypassPermissions`), `effort.level`, `model`, `context_window.context_window_size`, `hook_event_name`, and `agent_id`/`agent_type` inside subagents — [Hooks](https://code.claude.com/docs/en/hooks)

**Notification** — [Hooks: Notification](https://code.claude.com/docs/en/hooks#notification)
- Input adds `message`, optional `title`, `notification_type`. Matcher filters on type.
- Types: `permission_prompt` (permission waiting ~6 s without keystrokes; each keystroke defers it), `idle_prompt` (Claude finished ~60 s ago, user hasn't typed, no background agent running; NOT sent while waiting for a usage-limit reset), `auth_success`, `auth_storage_failure`, `elicitation_dialog`, `elicitation_url_dialog`, `elicitation_complete`, `elicitation_response`, `agent_needs_input`, `agent_completed` (only while agent view is open), `quota_auto_resume_fired`, `quota_auto_resume_stale`, `quota_auto_resume_disabled` (v2.1.234+), `plugin_notification`.
- Hooks fire even if desktop notifications are turned off (`preferredNotifChannel` only changes how the user is alerted).
- Notification hooks can't block; `systemMessage`/`continue` are discarded but `terminalSequence` is still emitted.

**PermissionRequest** — [Hooks: PermissionRequest](https://code.claude.com/docs/en/hooks#permissionrequest)
- "Use this event when you need a signal the moment Claude asks for permission to use a tool. Claude Code runs a Notification hook with the `permission_prompt` type only after the prompt has waited about six seconds."
- Input: `tool_name`, `tool_input` (no `tool_use_id`), optional `mcp_server`, optional `permission_suggestions` array (e.g. `{type:"addRules", rules:[{toolName:"Bash", ruleContent:"rm -rf node_modules"}], behavior:"allow", destination:"localSettings"}`).
- Output can decide: `decision.behavior` `"allow"|"deny"`, `updatedInput`, `updatedPermissions`, `message` (deny), `interrupt` (deny). Exit code 2 is NOT read as a decision here.
- Does not fire for sandboxed network requests; use `permission_prompt` notification for those.

**Stop** — [Hooks: Stop](https://code.claude.com/docs/en/hooks#stop)
- Fires when the main agent finishes responding. Not on user interrupt (→ `Interrupt`), not on API error (→ `StopFailure`).
- Input: `stop_hook_active`, `last_assistant_message` (the final response text; docs recommend it over reading the transcript at Stop time), `background_tasks` and `session_crons` arrays (lets a hook tell "done" from "paused waiting for background work").
- `decision:"block"` + `reason` keeps Claude working; 8-consecutive-continuation cap (`CLAUDE_CODE_STOP_HOOK_BLOCK_CAP`).

**StopFailure** — [Hooks: StopFailure](https://code.claude.com/docs/en/hooks#stopfailure)
- Fires instead of Stop when the turn ends due to an API error. Input: `error` ∈ `rate_limit`, `authentication_failed`, `oauth_org_not_allowed`, `account_on_hold`, `billing_error`, `invalid_request`, `model_not_found`, `server_error` (also for HTTP 529), `max_output_tokens`, `cloud_credential_error`, `unknown`; optional `error_details` (e.g. `"429 Too Many Requests"`); `last_assistant_message` holds the error string (e.g. `"API Error: Rate limit reached"`). Output ignored except `terminalSequence`.

**Interrupt** (v2.1.335+) — input `source` (`user|session|system`), `reason` (`stop|permission_denied|rewind|other`), optional `via` (`terminal|client`) — [Hooks: Interrupt](https://code.claude.com/docs/en/hooks#interrupt)

**SessionStart** — matcher/`source` ∈ `startup|resume|clear|compact|fork`; optional `model`, `agent_type`, `session_title`. On resume/fork (v2.1.251+): `seconds_since_last_response`, `context_tokens`, `prompt_cache_likely_expired`, `estimated_cache_write_usd`. Output can set `sessionTitle` (same as `/rename`). Only `command` and `mcp_tool` handler types — [Hooks: SessionStart](https://code.claude.com/docs/en/hooks#sessionstart)

**SessionEnd** — `reason` ∈ `clear|resume|logout|prompt_input_exit|other`; hooks share a 1.5 s budget; no decision control — [Hooks: SessionEnd](https://code.claude.com/docs/en/hooks#sessionend)

**SubagentStart/SubagentStop** (`agent_id`, `agent_type`; SubagentStop also has `last_assistant_message`), **TaskCreated/TaskCompleted**, **PreCompact/PostCompact** (matcher `manual|auto`), **CwdChanged**, **FileChanged**, **WorktreeCreate/Remove** — [Hooks](https://code.claude.com/docs/en/hooks)

**Handler types**: `command` (stdin JSON; fields `command`, `args` exec-form, `async`, `asyncRewake`, `shell`, `onFailure`), `http` (POST JSON to `url`, optional `headers` with `allowedEnvVars` interpolation, `onFailure` v2.1.295+), `mcp_tool`, `prompt` (LLM, 30 s), `agent` (experimental) — [Hooks](https://code.claude.com/docs/en/hooks)
- `"async": true` runs a command hook in the background without blocking Claude — [Hooks](https://code.claude.com/docs/en/hooks)
- On Windows, `shell:"bash"` runs in Git Bash; default is bash, or `powershell` when Git Bash isn't installed — [Hooks](https://code.claude.com/docs/en/hooks)
- `terminalSequence` output: Claude Code itself writes allowlisted OSC `0/1/2` (titles), OSC `9` (Windows Terminal/ConEmu/WezTerm notifications incl. `9;4` taskbar progress), OSC `99`, OSC `777`, or BEL. Only in interactive sessions, only from non-async hooks — [Hooks: terminal notifications](https://code.claude.com/docs/en/hooks#emit-terminal-notifications)

**Timeouts**: command/http/mcp 600 s; prompt 30 s; agent 60 s; UserPromptSubmit/Interrupt/model-switch 30 s; SessionEnd 1.5 s shared budget — [Hooks](https://code.claude.com/docs/en/hooks)

**Configuration locations** (entries merge across levels): `~/.claude/settings.json`, `.claude/settings.json`, `.claude/settings.local.json`, managed policy, plugin `hooks/hooks.json`, skill frontmatter, subagent frontmatter — [Hooks](https://code.claude.com/docs/en/hooks)
- `--settings <path-or-inline-JSON>`: "Values you set here override the same keys in your settings.json files for this session, but most lists merge"; file ≤ 2 MiB — [CLI reference](https://code.claude.com/docs/en/cli-reference)
- `disableAllHooks` / `allowManagedHooksOnly` (managed) can switch hooks and the custom status line off — [Settings reference](https://code.claude.com/docs/en/settings-reference)
- Env vars available to hooks: `CLAUDE_PROJECT_DIR`, `CLAUDE_EFFORT`, `CLAUDE_CODE_REMOTE`, plugin vars; hook processes inherit the parent env (minus scrubbed `OTEL_*`, `CLAUDE_CODE_OAUTH_TOKEN`) — [Hooks](https://code.claude.com/docs/en/hooks)

### Inferences
- Mapping for bode (replace screen-scraping):
  - "waiting for permission" → `PermissionRequest` (instant; carries tool + command text for the Radar card) + `Notification/permission_prompt` as fallback (covers sandbox network prompts). Clear the state on `PostToolUse`/`PermissionDenied`/`Interrupt(reason=permission_denied)`/next `UserPromptSubmit`.
  - "finished / your turn" → `Stop` (use `last_assistant_message` as the card's TL;DR source; check `background_tasks` non-empty → "paused, background work pending", not "done").
  - "asked a question" → `Notification/elicitation_dialog`, and `PermissionRequest` with `tool_name == "AskUserQuestion"`/`ExitPlanMode` (plan approval) — the docs mention these two tools need `updatedInput` on allow, implying they flow through PermissionRequest (verify on real build).
  - "error" → `StopFailure` with typed `error`; "usage limit" → `StopFailure(error=rate_limit)` plus `Notification/quota_auto_resume_*`. Screen-scraping of "You've hit your session limit · resets …" could become a fallback only (the reset time itself is better read from the status line `rate_limits.*.resets_at`, see §2).
  - "user is attending" → `UserPromptSubmit`; "session gone" → `SessionEnd`; "renamed/titled" → SessionStart `session_title`.
- Delivery to bode: simplest robust pattern is the wrapper passing `--settings` with an inline JSON that adds `http` hooks pointing at `http://127.0.0.1:<bode-port>/hook?pane=<id>` (or a `command` hook invoking a tiny `bode-hook.exe` that forwards stdin to a named pipe). Mark all bode hooks `async: true` except where a decision is wanted, so a dead bode never slows Claude. Caveat: if the Bash sandbox is on, the localhost host must be in `sandbox.network.allowedDomains` (docs say so for http hooks); a `command` hook avoids that.
- Because `session_id` is in every payload and bode already controls `--session-id`, correlation pane↔session is trivial.
- Optionally bode could *answer* permissions from its UI (allow/deny buttons) by having a synchronous PermissionRequest hook long-poll bode — "whichever decides first applies" when a dialog is also on screen. Higher risk; keep as a later feature.

### Gaps
- Did not verify empirically on Windows that `http` hooks to `127.0.0.1` work without sandbox config, nor the exact shape of `PermissionRequest` for `AskUserQuestion`. Test on a real build.
- Exact minimum Claude Code version for every field not listed; bode should feature-detect (e.g. tolerate missing fields).

## 2. Status line, headless/stream-json, Agent SDK, session state API, transcripts, OTel

### Takeaway
The status line command receives, on every assistant message (300 ms debounce) and optionally on a timer, a rich JSON including `rate_limits.five_hour/seven_day.used_percentage` + `resets_at`, cost, context %, lines changed, session name, PR status and prompt-cache warmth — this is the best official, non-scraping source of usage-limit and reset time per session. Claude Code also now ships its own multi-session supervisor ("agent view", `claude agents`) with a supported machine-readable API, `claude agents --json`, exposing `state` (`working|blocked|done|failed|stopped`) and `waitingFor`. Transcripts are JSONL but officially "internal… changes between versions".

### Cited Findings

**Status line** — [Status line docs](https://code.claude.com/docs/en/statusline)
- Configured via `statusLine` in settings (`type:"command"`, `command`, optional `refreshInterval` seconds ≥1, `hideVimModeIndicator`); works with `--settings` too (settings scope "Any file") — [Settings reference](https://code.claude.com/docs/en/settings-reference)
- Runs at session start/resume, on each new assistant message, `/compact` end, permission mode change, vim toggle, `refreshInterval` tick, when a `rate_limits.*.resets_at` passes, and when the prompt cache's `expires_at` passes. Debounced 300 ms; in-flight run cancelled if a new trigger arrives.
- Fields: `model.id`, `model.display_name`, `cwd`, `workspace.current_dir`, `workspace.project_dir`, `workspace.added_dirs`, `workspace.git_worktree`, `workspace.repo.{host,owner,name}`, `cost.total_cost_usd` (client-side estimate at list price), `cost.total_duration_ms`/`total_api_duration_ms` (shown in example), `cost.total_lines_added`, `cost.total_lines_removed`, `context_window.{total_input_tokens,total_output_tokens,context_window_size,used_percentage,remaining_percentage,current_usage}`, `exceeds_200k_tokens`, `effort.level`, `rate_limits.five_hour.{used_percentage,resets_at}`, `rate_limits.seven_day.{used_percentage,resets_at}`, `rate_limits.spend_limit.*` (gateway), `prompt_cache.{warm,ttl,expires_at,hit_ratio,misses,...}` (v2.1.251+), `session_id`, `session_name`, `prompt_id`, `transcript_path`, `version`, `output_style.name`, `vim.mode`, `agent.name`, `worktree.*`, `pr.{number,url,review_state,kind}`.
- `rate_limits` "appears only for claude.ai Pro, Max, and Ultra subscribers … only after the first API response in the session. Each window … may be independently absent, and Claude Code drops a window once its `resets_at` time passes." `resets_at` is Unix epoch seconds.
- `context_window.used_percentage` is relative to the auto-compact window since v2.1.336 (before: of `context_window_size`).
- Windows: status line runs through Git Bash if installed, else PowerShell; use forward slashes in paths; `powershell -NoProfile -File C:/…/statusline.ps1` works.

**Usage limit behavior (relevant to bode's "resume after limit" feature)**
- Messages: `You've hit your session limit · resets 3:45pm`, `…weekly limit · resets Mon 12:00am`, `…Opus limit…`, `…Sonnet limit…`; session and weekly limits are shared across models, Opus/Sonnet limits only per family; warning before: `You've used 85% of your session limit · resets 3:45pm` — [Errors](https://code.claude.com/docs/en/errors)
- `autoContinueAtUsageLimit` (default `true`, v2.1.234+): "After a claude.ai usage limit stops your session, wait in the open session and continue the task automatically after the reset." Scope user/managed/`--settings` only; a project file setting it turns it off — [Settings reference](https://code.claude.com/docs/en/settings-reference)
- Notification types `quota_auto_resume_fired` / `_stale` (machine slept >~30 min: waits for Enter) / `_disabled` report the outcome — [Hooks](https://code.claude.com/docs/en/hooks#notification)
- For unattended runs: `CLAUDE_CODE_RETRY_WATCHDOG=1` keeps retrying 429/529, `CLAUDE_CODE_RETRY_WATCHDOG_MAX_USAGE_LIMIT_WAIT_MS` caps how long one request waits for a usage-limit reset — [Errors](https://code.claude.com/docs/en/errors)

**Agent view / `claude agents --json`** — [Agent view](https://code.claude.com/docs/en/agent-view)
- "`claude agents --json` is the supported way to read session state from outside Claude Code, for example from a status bar, a scheduler, or another Claude session that supervises background work. Poll `claude agents --json --all`…"
- Fields: `cwd`, `kind` (`interactive|background`), `startedAt` (ms), `id` (short, background), `state` (`working|blocked|done|failed|stopped`), `pid`/`status` (`busy|waiting|idle`) while process alive, `waitingFor` (`permission prompt`, `input needed`, `sandbox request`, `worker request`, `dialog open`), `sessionId`, `name`.
- "A session that finished its turn and is waiting for your next instruction reads `done`, not `blocked`. `blocked` always means the session needs something from you."
- Files under `~/.claude/jobs/<id>/` are explicitly not a stable interface.
- Agent view UI ideas: groups `Ready for review` / `Needs input` above `Working` / `Completed`; Haiku-generated one-line row summary (updated ≤ every 15 s from recent output without a model call, fresh model summary at each turn end, rewritten every few minutes during long turns); blocked rows show the question being asked; peek panel (`Space`) + reply without attaching; `/stop` reply; pin (`Ctrl+T`); PR badge `#N`; filters `s:blocked`, `#1234`; terminal tab title shows `2 awaiting input · claude agents`; group by state or directory (`Ctrl+S`); background sessions get isolated git worktrees under `.claude/worktrees/`; a supervisor daemon keeps sessions alive, survives sleep, restarts crashed sessions; `claude attach`, `claude logs`, `claude stop`, `claude --bg`, `/background`, `/fork`.
- Windows specifics exist (e.g. stale `daemon.lock` fix in v2.1.257; `taskkill` for stuck supervisor).

**Headless / stream-json / SDK** — [Headless](https://code.claude.com/docs/en/headless); [CLI reference](https://code.claude.com/docs/en/cli-reference)
- `claude -p --output-format json|stream-json`, `--input-format stream-json`, `--include-partial-messages`, `--replay-user-messages`, `--json-schema`. JSON result includes `session_id`, usage, `total_cost_usd`, per-model cost, `is_error`, `subtype`, `permission_denials`.
- stream-json events: `system/init` (model, tools, MCP servers, plugins, `capabilities` array for feature detection, e.g. `interrupt_receipt_v1`), `system/api_retry` (with `error` category and, with retry watchdog, `usage_limit.resets_at`), `permission_denied` system messages, hook_started/progress/response.
- "Ask an existing session a question": `claude -p --resume <id> --output-format json "summarize what we changed" | jq -r .result` — [Sessions](https://code.claude.com/docs/en/sessions)
- `PermissionRequest` hooks run alongside an Agent SDK `canUseTool` callback / `--permission-prompt-tool`; "whichever decides first applies" — [Hooks](https://code.claude.com/docs/en/hooks#permissionrequest)
- Claude Desktop and the VS Code extension host Claude Code via the SDK's `canUseTool` callback — [Hooks](https://code.claude.com/docs/en/hooks#notification)

**Sessions / transcripts** — [Sessions](https://code.claude.com/docs/en/sessions)
- Stored at `~/.claude/projects/<project>/<session-id>.jsonl`, `<project>` = cwd with non-alphanumerics → `-` (truncated to 200 chars + hash). Default retention 30 days (`cleanupPeriodDays`). `CLAUDE_CONFIG_DIR`, `CLAUDE_CODE_PROJECT_DIR_NAME` move/name it.
- "The entry format is internal to Claude Code and changes between versions, so scripts that parse these files directly can break on any release."
- `--resume` accepts an ID, a name/title, or an absolute `.jsonl` path; `--session-id <uuid>`; `--name/-n`; `--fork-session`. Resuming the same session in two processes concurrently writes to one transcript and can lose messages — use `--fork-session`.
- Unnamed sessions get a Haiku-generated title from the first prompt (usable as a resume handle); disabled by `CLAUDE_CODE_DISABLE_TERMINAL_TITLE=1`.

**OpenTelemetry** — [Monitoring usage](https://code.claude.com/docs/en/monitoring-usage)
- Metrics: `claude_code.session.count`, `claude_code.lines_of_code.count`, `claude_code.pull_request.count`, `claude_code.commit.count`, `claude_code.cost.usage`, `claude_code.token.usage`, `claude_code.code_edit_tool.decision`, `claude_code.active_time.total`.
- Events include `api_request`, `api_error`, `tool_decision`, `tool_result`, `compaction`, `subagent_completed`, `permission_mode_changed`, `hook_execution_start/complete`; trace span `claude_code.tool.blocked_on_user` measures time a tool call waited for the user.

### Inferences
- bode should register a status line command (via the wrapper's `--settings`) that forwards the JSON to bode (and still prints something short, or chains the user's existing status line). That gives per-session cost, context %, lines changed, PR, and — crucially — the exact `five_hour.resets_at`/`seven_day.resets_at`, replacing parsing "resets 11:59pm" (which lacks date/timezone). Caveat: it only updates on events; set `refreshInterval` (e.g. 30–60 s) so values stay fresh while idle.
- Big product decision: Claude Code's built-in `autoContinueAtUsageLimit` (default on) now does what bode's "resume work stopped by usage limit" feature does, inside the same process. bode should (a) detect it via `quota_auto_resume_*` notifications and show "auto-continues at 23:59" instead of re-sending prompts itself, and (b) only fall back to its own resume when `quota_auto_resume_stale/disabled` fires or the process died. Double-resuming (bode pastes "continue" while Claude auto-continues) is a risk to test.
- `claude agents --json` is an official state oracle but it covers background sessions and live interactive processes; bode's sessions run inside herdr-core terminals as interactive sessions — the `pid/status/waitingFor` fields are documented "while the process is alive", so polling it may give a second opinion for bode's own sessions. Needs testing on Windows.
- Agent view is effectively a first-party competitor to bode's supervisor; its UX (state groups, Haiku one-line summaries, peek-and-reply, PR badges) is a strong, validated reference design.
- For "TL;DR of what the agent did": use `Stop.last_assistant_message` (free), or `claude -p --resume <id> --fork-session --output-format json "summarize in 1 line"` (costs a request; `--fork-session` avoids writing into the live transcript — inference based on the concurrency warning).
- OTel could feed bode's "Desempenho" screen (active time, lines, commits, cost) via a local OTLP receiver, but that's heavier than the status line; optional.

### Gaps
- Exact list of all `cost.*` fields beyond those quoted (the example shows duration fields; not verified line-by-line).
- Whether `claude agents --json` lists interactive sessions launched outside agent view on Windows in practice.
- Agent SDK detailed API (TypeScript/Python `query()`, `canUseTool`) was not read in depth.

## 3. Usage/limit visibility and community dashboards/viewers

### Takeaway
Official: status line `rate_limits`, `/usage`, warnings at ~85%, and `autoContinueAtUsageLimit`. Community tools (ccusage, Claude-Code-Usage-Monitor) estimate usage by parsing local JSONL transcripts; their plan limits are estimates, and the monitor itself now recommends the official status line for team plans. Session viewers (claude-code-log) show what can be mined from transcripts.

### Cited Findings
- `/usage` shows plan limits and reset times; `/usage-credits` buys extra usage; the Desktop app has a usage ring and an "Auto-continue when limits reset" checkbox — [Errors](https://code.claude.com/docs/en/errors)
- ccusage "reads local usage data from coding agent CLIs and turns it into daily, weekly, monthly, and session reports" and now supports ~20 CLIs (`ccusage claude daily`, `codex`, `gemini`, `opencode`, …) — [ccusage README](https://github.com/ryoppippi/ccusage/blob/main/apps/ccusage/README.md)
- Claude-Code-Usage-Monitor: views `realtime, daily, monthly, session, entries, sessions, burn-rate`; plans `pro, max5, max20, team, custom`; default "Custom" plan computes P90-based personal limits from the last 192 hours; "reset-aware pace" forecasting; `--title-format "{pct}% {plan}"` terminal title template; team plan marked "estimate / unverified — prefer official statusline" — [Claude-Code-Usage-Monitor README](https://github.com/Maciek-roboblog/Claude-Code-Usage-Monitor)
- claude-code-log: converts JSONL to HTML/Markdown; TUI browser with summaries and resume; watch mode; per-message and per-session token usage; full-text archive search (`serve`); timeline view; sub-agents and rewind forks shown as foldable branches; date filters ("today", "last week") — [claude-code-log README](https://github.com/daaain/claude-code-log)
- opcode (Tauri desktop GUI): visual project browser over `~/.claude/projects/`, session history with resume, "Session Insights" (first messages, timestamps), custom agents library, usage analytics dashboard, timeline & checkpoints — [opcode README](https://github.com/winfunc/opcode)

### Inferences
- Minable from transcripts (unstable format, so treat as best-effort): per-message token usage (input/output/cache), model, tool calls (tool name + input → files edited, commands run), timestamps (active time, time waiting), sub-agent branches, summaries. Prefer the status line and hooks (`PostToolUse` with `tool_name` Edit/Write → "files touched" list) for live data, and transcripts only for history screens.
- A bode "limits bar" could show one shared 5h/7d gauge (it's account-wide, so take the max/latest across sessions) plus a "burn-rate → projected hit time" like Usage-Monitor's pace forecast.

### Gaps
- No primary source found for the exact token/message allowances per plan (Anthropic doesn't publish fixed numbers; the monitor's 88k/220k figures are community estimates).

## 4. Community supervisors: features worth copying

### Takeaway
The supervisors converge on: per-task git worktree isolation, a session list with busy/waiting/idle states, status-change hooks, restore-after-restart, diff review before push, and (risky) auto-approve. CCManager's "configurable state detection strategies" is screen-scraping per CLI — the same approach bode uses — while Claude Code's own agent view now offers state via hooks/JSON.

### Cited Findings
- claude-squad (`cs`, tmux-based): manages Claude Code/Codex/Gemini/Aider; tasks run in background incl. `--autoyes`; each task gets an isolated git workspace; review changes before applying, checkout before pushing; keys `n` new, `N` new with prompt, `D` kill, `↵/o` attach, `ctrl-q` detach — [claude-squad README](https://github.com/smtg-ai/claude-squad)
- CCManager: no tmux; sessions across worktrees and multiple projects; states Waiting/Busy/Idle shown in menu; "Restore sessions after a restart" (re-runs each session's command preset in its worktree under its name; terminal output and conversation are *not* restored); copy Claude session data between worktrees; `.worktreeinclude` to carry gitignored files (`.env`) into new worktrees; status change hooks (notifications, time-in-state tracking); worktree post-creation hooks; auto worktree dir naming from `{branch}`; devcontainer support; "Auto Approval (experimental)" using Haiku to decide if a prompt needs a human, safe fallback to manual on error/timeout, any key cancels; record in `%APPDATA%\ccmanager\sessions.json` on Windows — [CCManager README](https://github.com/kbwo/ccmanager)
- CCManager criticizes claude-squad: "Claude Squad doesn't show session states in its menu, making it hard to know which sessions need attention", and AutoYes "bypasses Claude Code's built-in security confirmations" — [CCManager README](https://github.com/kbwo/ccmanager)
- cc-sessions: hook-enforced "DAIC" (discuss → align → implement → check) workflow; locked approved todo lists to prevent scope creep; state in `sessions/sessions-state.json`; enhanced statusline with git ahead/behind — [cc-sessions README](https://github.com/GWUDCAP/cc-sessions)
- crystal (stravu) README now points to Nimbalyst; coder/agentapi README says "AgentAPI is deprecated and no longer maintained" — [crystal README](https://github.com/stravu/crystal); [agentapi README](https://github.com/coder/agentapi)
- Claude Code agent view itself: state groups, Haiku summaries, peek/reply, PR badge, worktree isolation, supervisor daemon — [Agent view](https://code.claude.com/docs/en/agent-view)

### Inferences (features for bode, ranked by value/effort)
1. Hook-driven state (replace scraping) + status-line-driven usage/cost/context per card.
2. One-line, model-written "what it's doing / what it needs / what it produced" per task (agent view pattern), shown in Radar; blocked cards show the literal question/command.
3. Peek-and-reply from Radar without switching tabs (send text into the pane), plus quick buttons for permission prompts.
4. PR/MR badge per task from status line `pr.*` (bode already has GitLab; `pr.kind:"mr"` covers GitLab).
5. `.worktreeinclude`-style copying of gitignored files into new worktrees.
6. Time-in-state tracking (how long each Claude waited for me) → "Desempenho" metric and Radar priority.
7. Optional AI auto-approve for low-risk prompts (CCManager-style, Haiku verifier, safe fallback) — or simply encourage Claude Code's own `auto` permission mode.

### Gaps
- Could not fetch star counts/activity (GitHub API blocked). Did not review Claudable, claudecodeui, cui, Conductor, or Vibe Kanban READMEs.

## 5. Attention management: evidence and patterns for "what needs me"

### Takeaway
Evidence favors: deferring/batching non-urgent alerts (bounded deferral; 3×/day batching improved well-being while hourly batching didn't), interrupting at task boundaries rather than mid-task, keeping a persistent "needs me" queue to avoid FoMO, and splitting agent asks into notify / question / review. Windows toasts allow up to 5 buttons, `reminder` (stays until dismissed) and `urgent` (breaks through Focus Assist) scenarios, and headers to group.

### Cited Findings
- Interrupted people complete tasks faster but with significantly higher stress, frustration, time pressure and effort (NASA-TLX), with no difference in errors — [Mark, Gudith & Klocke, CHI 2008](https://www.ics.uci.edu/~gmark/chi08-mark.pdf)
- Field data: ~82% of interrupted work resumed same day, but after an average of 23 min 15 s — [Mark, KM Forum 2008 slides](https://isr.uci.edu/events/KM-Forum-2008/presentations/Mark-KM-Forum08.pdf) (slides, not peer-reviewed paper)
- Interrupting at predicted low-workload moments caused less resumption lag and annoyance — [Iqbal & Bailey, CHI 2005](https://www.interruptions.net/literature/Iqbal-CHI05-p1489-iqbal.pdf); interruptions at coarse breakpoints ≈ no interruption, fine breakpoints → longer resumption and more frustration (thesis-level evidence) — [search summary of Powers thesis via core.ac.uk](https://core.ac.uk/works/78990140); counterpoint: longer resumption lag can reduce errors (Brumby et al.) — same search, uncertain source
- Batching notifications 3×/day (9am/3pm/9pm) made people feel more attentive, productive, in better mood, more in control; hourly batching had few benefits; no notifications at all → more anxiety and FoMO (n=237, 2 weeks) — [Fitz et al. 2019, Computers in Human Behavior](https://scholars.duke.edu/display/pub1402953); [PDF](https://static1.squarespace.com/static/57a40c19414fb54f51f8095f/t/614a55faa7b89e25f4e48ad1/1632261627146/2019+Fitz+Batching.pdf)
- Bounded deferral: hold an alert while the user is busy, up to a maximum deferral time, then deliver; small bounded delays "significantly minimize costly interruptions in return for relatively small delays" — [Horvitz et al., Balancing Awareness and Interruption](https://www.erichorvitz.com/bdef_studies.htm); [Principles of bounded deferral](https://erichorvitz.com/bounded_deferral.pdf)
- Ambient agents HITL patterns: **notify** (FYI, no action), **question** (agent needs info), **review** (approve/edit/reject proposed action), surfaced in an "Agent Inbox" — [LangChain, Introducing ambient agents](https://blog.langchain.com/introducing-ambient-agents); "on-the-loop" oversight (see steps, pause, give feedback, continue) — [LangChain, UX for Agents Part 2](https://blog.langchain.com/ux-for-agents-part-2-ambient)
- Claude Code itself delays `permission_prompt`/`elicitation` notifications ~6 s and `idle_prompt` ~60 s and only sends them when the user "appear[s] to be away from the terminal" (keystrokes defer) — a built-in bounded-deferral policy — [Hooks: Notification](https://code.claude.com/docs/en/hooks#notification)
- Windows toasts (from Microsoft doc snippets via search; learn.microsoft.com not directly reachable): `actions` up to 5 buttons (and 5 inputs); `scenario="reminder"` is pre-expanded and stays on screen until dismissed, but is ignored unless a button activates in background; `scenario="urgent"` marks high priority and can break through Focus Assist / Do Not Disturb (user-configurable); `header` element groups notifications in Notification Center — [Toast schema](https://learn.microsoft.com/en-us/windows/apps/design/shell/tiles-and-notifications/toast-schema); [AppNotificationButton](https://docs.microsoft.com/en-us/windows/windows-app-sdk/api/winrt/microsoft.windows.appnotifications.builder.appnotificationbutton); [actions element](https://learn.microsoft.com/en-us/uwp/schemas/tiles/toastschema/element-actions)
- Windows Terminal supports OSC 9 notifications and OSC `9;4` taskbar progress (Claude Code can emit them) — [Hooks: terminal notifications](https://code.claude.com/docs/en/hooks#emit-terminal-notifications)

### Inferences (design proposals for bode)
- Three urgency tiers: (1) **blocking-now** (permission prompt, question, plan approval, auth error) → taskbar flash + toast with buttons, after a short bounded deferral (e.g. 5–10 s, cancelled if user is already in that pane or answers); (2) **ready for review** (Stop with work done) → silent badge + Radar entry, toast only if user idle or batched digest; (3) **FYI** (limit auto-continue fired, compaction, subagent done) → log/feed only.
- Interrupt at boundaries: detect the user's own typing/activity in bode (keystrokes in another pane) and defer non-blocking toasts until a pause, capped by a max deferral (bounded deferral), mirroring Claude Code's own ~6 s keystroke deferral.
- Digest mode: optional "batch" setting (e.g. every 30–60 min or on demand) for review-tier items; evidence says too-frequent batching (hourly) gives little benefit and zero notifications increases FoMO, so keep a persistent always-visible counter ("3 waiting") rather than going silent.
- Radar ordering: blocking > review > FYI; within tier, sort by time-waiting (longest first) and cost of idleness (e.g. a blocked session holding a warm prompt cache that expires soon — `prompt_cache.expires_at` from status line — is more urgent than a cold one; resuming cold costs `estimated_cache_write_usd`).
- Toast design: title = task name; body = the literal question/command (from PermissionRequest `tool_input` or `last_assistant_message` first line); buttons ≤ 3 in practice: "Abrir", "Permitir" (only for low-risk), "Adiar 15 min"; use toast `tag/group` per session so a new state replaces the old toast instead of stacking (tag/group replacement is standard in the toast API but was not verified from the docs this session); `header` to group all bode toasts.
- Use a TL;DR per card on Stop: "did X, changed N files (+a/−r lines), needs Y" composed from `last_assistant_message`, status line `cost.total_lines_*`, and PostToolUse file list — no extra model call needed for the basic version.

### Gaps
- Could not open Microsoft's toast UX guidance page (network block); tag/group replacement semantics, expiration, and Focus Assist details should be checked directly.
- No peer-reviewed study found specifically on supervising multiple AI coding agents; evidence above is from general interruption/notification research and vendor UX writing.
