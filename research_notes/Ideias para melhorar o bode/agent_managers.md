# Parallel coding-agent orchestrators: features and UX patterns that bode could adopt

Research date: 2026-12-22. Method: web search plus fetches. Note on coverage: conductor.build/docs, vibekanban.com and habr.com could not be fetched from this session (network allowlist), so Conductor details come from (a) search snippets of its changelog and (b) a very detailed third-party research issue on GitHub (deathemperor/infinitus#270) that catalogued Conductor's public docs/changelog at version 0.84.2 (2026-09-07). GitHub READMEs were fetched directly. Many Claude Code desktop / Codex / Cursor details come from third-party guides, which are marked as such.

## Q0. Which tools exist and what is their state (Dec 2026)?

### Takeaway
The category consolidated hard in 2026: several standalone orchestrators died or were sunset (Terragon, Vibe Kanban, Jules, Crystal -> Nimbalyst), while vendors (Anthropic, OpenAI, Cursor, GitHub, Warp, Zed, Devin) shipped their own multi-agent views. Conductor (Mac only) is the reference product for UX detail; Paradev/Superset and Nimbalyst are the most active open alternatives; nobody serious covers Windows + GitLab + Jira, which is bode's niche.

### Cited Findings
- **Conductor** (conductor.build): closed source, Mac only; drives Claude Code through the Claude Agent SDK and also bundles Codex, OpenCode and Cursor Agent SDK (0.84.0, 2026-09-02); $22M Series A 2026-03-30; free tier local-only, Pro $50/mo adds cloud/API/multiplayer — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270). Changelog reached ~v0.107.0 by 2026-12-18 per search snippets — [Conductor changelog](https://www.conductor.build/changelog), [Releasebot](https://releasebot.io/updates/conductor).
- **Claude Squad** (`cs`): TUI on tmux, worktree per session, supports Claude Code, Codex, Gemini, Aider (+OpenCode, Amp); AGPL-3.0 — [GitHub](https://github.com/smtg-ai/claude-squad), [Munder Difflin comparison](https://munderdiffl.in/blog/claude-code-orchestration-tools-compared/).
- **Crystal** deprecated Feb 2026, replaced by **Nimbalyst** (MIT, macOS/Windows/Linux + iOS companion; Claude Code + Codex, OpenCode/Copilot alpha) — [stravu/crystal](https://github.com/stravu/crystal), [nimbalyst/nimbalyst](https://github.com/nimbalyst/nimbalyst), [nimbalyst.com/crystal](https://nimbalyst.com/crystal/).
- **Vibe Kanban**: Bloop announced shutdown 2026-04-10; remote services ran 30 more days then the app became fully local; cloud kanban issues/comments/projects/orgs removed; code Apache-2.0, community-maintained; reason: most users were free tier — [search summary of vibekanban.com/blog/shutdown](https://vibekanban.com/blog/shutdown), [Nimbalyst blog](https://nimbalyst.com/blog/vibe-kanban-after-bloop-whats-next/), [GitHub README banner](https://github.com/BloopAI/vibe-kanban).
- **Terragon**: shut down; open-source snapshot dated 2026-01-16; it was a cloud background-agent orchestrator (Claude Code, Codex, Amp, Gemini) that output PRs — [terragon-oss README](https://raw.githubusercontent.com/terragon-labs/terragon-oss/main/README.md), [Imbue Sculptor announcement](https://imbue.com/blog/sculptor-announce).
- **Google Jules**: wind-down announced 2026-10-29; read-only after 2026-11-11; shutdown 2026-12-31; folded into Antigravity — [magica.com](https://magica.com/news/google-jules-coding-agent-shutdown-december-2026), [TechRadar](https://techradar.com/pro/google-kills-off-jules-its-ai-coding-agent-which-promised-to-do-all-the-jobs-you-didnt-want-to) (TechRadar prints 2027, almost certainly a typo).
- **Sculptor** (Imbue): one container per agent (not worktrees), "5+ agents on 5+ tickets", uses your Claude plan; reportedly open-sourced (MIT) mid-2026 (secondary sources) — [imbue.com/product/sculptor](https://imbue.com/product/sculptor), [alphasignal](https://alphasignal.ai/news/imbue-opens-sculptor-a-free-app-running-coding-agents-in-parallel).
- **uzi** (devflowinc): Go CLI, worktree + tmux per agent; 63 commits, 583 stars, no releases; looks dormant — [GitHub](https://github.com/devflowinc/uzi).
- **Superset -> renamed Paradev**: open source; 20+ CLI agents built in (Claude Code, Codex, Cursor Agent, Amp, Devin, Gemini, Copilot, OpenCode...); macOS + experimental Linux, **no Windows yet**; iOS/Android with Pro — [README](https://github.com/superset-sh/superset/blob/main/README.md), [superset.sh](https://superset.sh/).
- **Claude Code desktop** (Code tab): multi-session sidebar, drag-and-drop panes and rebuilt diff viewer reportedly shipped 2026-04-14; macOS + Windows, Linux beta (third-party guides) — [aimadetools](https://www.aimadetools.com/blog/claude-code-desktop-redesign-guide/), [developertoolkit.ai](https://developertoolkit.ai/en/claude-code/build/desktop-app/).
- **Codex app**: macOS launch 2026-02-02, Windows 2026-03-04 (v26.304); reportedly merged into the ChatGPT desktop app 2026-07-09 and docs moved to learn.chatgpt.com (secondary sources) — [Verdent](https://www.verdent.ai/guides/what-is-codex-app), [agentastic](https://www.agentastic.dev/compare/codex-app-vs-cli), [learn.chatgpt.com worktrees](https://learn.chatgpt.com/docs/environments/git-worktrees).
- **Cursor 3 Agents Window**: agents in parallel across local, worktree, cloud and SSH; tiled panes since 3.1 (third-party) — [agentpatterns.ai](https://www.agentpatterns.ai/tools/cursor/agents-window/), [DataCamp](https://www.datacamp.com/blog/cursor-3).
- **GitHub Agent HQ / VS Code "Agent Sessions" view**: one sidebar listing local chat, Copilot coding-agent (cloud) and Copilot CLI sessions; Claude and Codex agents in Agent HQ public preview 2026-02-04 for Pro+/Enterprise — [VS Code blog](https://code.visualstudio.com/blogs/2025/11/03/unified-agent-experience), [GitHub blog](https://blog.github.com/news-insights/company-news/welcome-home-agents/), [fundesk](https://www.fundesk.io/github-agent-hq-multi-agent-development-guide).
- **Warp**: Agent Management Panel listing agents across tabs; notifications for Oz agent, Claude Code, OpenCode; Oz is a "multi-harness control plane" for Claude Code/Codex/Warp Agent (May 2026) — [Warp docs: multiple agents](https://docs.warp.dev/guides/agent-workflows/how-to-run-multiple-ai-coding-agents/), [Warp docs: notifications](https://docs.warp.dev/agent-platform/local-agents/agent-notifications), [Warp orchestration](https://docs.warp.dev/platform/orchestration/).
- **Zed**: agent panel with threads, `spawn_agent` subagents (0.227.0, Mar 2026), native OS notifications (v1.32) — [Zed docs](https://zed.dev/docs/ai/agent-panel), [Zed 0.227.0](https://zed.dev/releases/preview/0.227.0).
- **Amp**: threads referenceable by ID (`@T-{id}`), `/handoff` to a new thread with a goal (Jan 2026), remote "Orbs" per thread; status of handoff after a May 2026 rebuild is contested — [ampcode.com/news/ask-to-handoff](https://ampcode.com/news/ask-to-handoff), [Tessl](https://tessl.io/blog/amp-retires-compaction-for-a-cleaner-handoff-in-the-coding-agent-context-race), [devthrottle](https://devthrottle.com/coding-agents/amp).
- **Devin Desktop**: Agent Window mirrors web app (sessions sidebar, session view, Automations, Review, Wiki, ⌘K palette); diff summary on a collapsed agent group opens a multi-diff editor; ACU usage in `/usage` — [Devin Desktop changelog](https://docs.devin.ai/desktop/changelog).
- Others surfaced but not researched: Agentastic.dev (Ghostty + worktrees) — [Show HN](https://news.ycombinator.com/item?id=46501758); many SEO "alternatives" sites (Abralo, Maestro, OrbitDev, AgentsRoom, CodeAgentSwarm).

### Inferences
- Standalone orchestrators that only wrap worktrees + chat are being squeezed by vendor apps (Claude Code desktop now has worktrees, diff comments, archive). bode's defensible value is what vendors won't do: Jira + GitLab MR integration, Windows-native, Radar of "what needs me", category grouping, Pendências. Ideas below should deepen that, not chase generic chat UI.
- herdr (bode's terminal runtime) is itself cited as the reference for multi-agent status panels in the Warp issue (see Q1) — bode should reuse herdr's status manifests rather than inventing its own heuristics.

### Gaps
- Could not fetch Conductor's own docs pages, Vibe Kanban's shutdown post, or habr's hands-on comparison (network block). Sculptor's open-source/MIT status only from secondary sources.

## Q1. How do they present many agents at once, and how do they show status?

### Takeaway
Three patterns dominate: (1) a sidebar list with per-row status pills and an "attention" ordering (Conductor, Warp prototype, Claude Code desktop, VS Code Agent Sessions); (2) a kanban by lifecycle phase (Conductor's PR grouping, Nimbalyst, Vibe Kanban); (3) tiled panes/grids (Cursor 3.1, Claude Code desktop panes). The most refined status vocabulary distinguishes "done-unseen" from "idle-seen" and "blocked on permission" from "waiting for an answer".

### Cited Findings
- **Conductor status signals**: working animation, "needs permission" indicator (0.44.0), awaiting-response tab icons (0.29.0), awaiting input during planning (0.28.1), unread dot (0.25.11) — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Conductor PR-lifecycle grouping**: sidebar groups workspaces into backlog / in progress / in review / done (0.35.0, 2026-02-11), also showing GitHub status, CI and conflicts — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Conductor navigation**: ⌘⌥L jumps to the next chat needing attention; ⌘⌥↑/↓ moves between workspaces (0.81.0); ⌘1–9 jumps by position (0.82.0). The list reorders on activity (contrasted with T3 Code's "never reorder" rule) — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- Conductor Home can **sort workspaces by cost**; remembers list vs tree view per workspace; workspace renaming (0.54.0) — [Conductor changelog search summary](https://www.conductor.build/changelog), [0.54.0](https://www.conductor.build/changelog/0.54.0-new-queue-diff-diffs).
- **Warp community prototype "inspired by herdr's agents panel"** (2026-10-07): AGENTS section at the bottom of the vertical tabs panel, listing CLI agents across all windows/tabs. Row = agent icon, project dir, "agent · branch", tinted with the tab colour, coloured left bar when attention needed. Status pills: BLOCKED, FAILED, DONE (stopped, not yet seen), WORKING, IDLE (stopped and seen), RUNNING (no status source). Ordering toggle: grouped (window→tab→pane) vs priority (blocked → failed → unseen done → working → idle). Click focuses the agent's terminal even in another window. For agents without a status plugin, status is read from the bottom of the terminal screen using rules adapted from **herdr's agent manifests** (Apache-2.0) — [warp#14118](https://github.com/warpdotdev/warp/issues/14118).
- Original Warp request statuses: running, waiting for input, blocked, completed, errored; per-instance labels; audible alert; "spaces" for different sets of tabs — [warp#14118](https://github.com/warpdotdev/warp/issues/14118).
- **uzi `ls`** table columns: AGENT, MODEL, STATUS, DIFF (+added/-removed), ADDR (agent's localhost dev-server URL), PROMPT; `-w` watch mode refreshes every second — [uzi README](https://github.com/devflowinc/uzi).
- **Claude Squad**: list + bottom command bar; `tab` toggles preview (live terminal) vs diff tab for the selected session — [claude-squad README](https://github.com/smtg-ai/claude-squad).
- **Paradev/Superset**: sidebar shows working indicator per agent and flags workspaces needing you; status depth varies per agent (Claude Code reports both finished and waiting-for-input; some agents only report finish); a **Usage page** for agents that support it; ports grouped by workspace — [README](https://github.com/superset-sh/superset/blob/main/README.md).
- **Nimbalyst**: kanban board tracking every session, with phases and worktrees; search/resume; sessions linked to the files they touched and files back to sessions; mobile dashboard shows which agents need you vs still working — [GitHub](https://github.com/nimbalyst/nimbalyst), [nimbalyst.com kanban](https://nimbalyst.com/kanban-for-claude-code/).
- **Cursor 3.1**: tiled panes; drag agents between tiles (third-party) — [DataCamp](https://www.datacamp.com/blog/cursor-3).
- **Devin Desktop**: agent *groups* that collapse, with a diff summary on the collapsed group — [Devin changelog](https://docs.devin.ai/desktop/changelog).
- **Zed**: Threads sidebar across projects (third-party); panel summarizes edited files and line counts per thread — [Zed docs](https://zed.dev/docs/ai/agent-panel), [digitalapplied](https://www.digitalapplied.com/blog/zed-ai-coding-deep-dive-multiplayer-agents-2026).
- **VS Code Agent Sessions**: one sidebar mixing local, cloud (Copilot coding agent) and CLI sessions — [VS Code blog](https://code.visualstudio.com/blogs/2025/11/03/unified-agent-experience).

### Inferences (ideas for bode)
- Adopt the **seen/unseen distinction**: "Claude terminou (não visto)" ranks high in Radar; once the user opens the task it decays to "idle". bode's Radar already ranks by need; adding an explicit unseen flag fixes the common "I saw it, why is it still at the top" annoyance.
- Split **"pedindo permissão" vs "fez uma pergunta" vs "plano pra revisar"** — Conductor notifies separately for each. Different urgency.
- **Next-needing-attention hotkey** (Conductor ⌘⌥L; infinitus cloned it as mod+alt+n). Cheap; complements Radar.
- **Ctrl+1..9 by sidebar position** and alt+up/down between tasks.
- **Row anatomy** from the Warp/herdr prototype: coloured left bar for attention, "agent · branch", diff stat (+/-), dev-server port link (uzi ADDR). Add +N/-M to the sidebar row.
- **Toggle sidebar ordering**: by category (current) vs by priority (Radar order) — one key.
- **Lifecycle columns** (backlog/in progress/in review/done) map naturally onto Jira status + MR state; bode could offer a kanban view of the same tasks, driven by Jira/GitLab state rather than manual drag.
- Reuse **herdr agent manifests** for screen-based status detection of non-Claude agents (Codex etc.) if bode ever supports them.

### Gaps
- No primary screenshots of Conductor's sidebar; exact colours/animations not documented. Cursor Agents Window status vocabulary not found.

## Q2. Diff review, commenting back to the agent, PR/merge, tests/preview per worktree

### Takeaway
The converged loop is: in-app diff viewer → click/select lines to comment → comments become attachments to the next prompt → agent fixes → commit/push/PR/merge from the same app, with CI checks and review threads pulled in. Conductor and Paradev go furthest (PR page with checks, automerge); Claude Code desktop adds an AI "Review code" pass; preview is handled via per-worktree run scripts or an in-app browser.

### Cited Findings
- **Conductor diff viewer** (⌘⇧D): split/unified, J/K file navigation, edit-in-diff default since 0.84.0; line comments become composer attachments; Claude can comment on your diff (0.29.0) — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- Conductor 0.54.0 (2026-05-18): jump-to-next-comment shortcut, folder grouping, hide whitespace — [0.54.0](https://www.conductor.build/changelog/0.54.0-new-queue-diff-diffs). Agents can read review comments you left even before a PR exists; multiline comments + markdown (March 2026); diff comments can be hidden — [changelog](https://www.conductor.build/changelog).
- **Conductor Checks tab**: CI, deployments, review threads and todos that block merge. **PR page** (0.73.0, 2026-07-07): comments, checks, title/description editing, merge, automerge. Shortcuts ⌘⇧P create PR, ⌘⇧Y commit+push, ⌘⇧L pull latest main — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- T3 Code (upstream of infinitus) has **"fix failing checks" and "resolve conflicts" prompt chips** — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Paradev**: select diff lines to send feedback to agent; commit/push/open PR from viewer; PR Code tab lets you send selected lines to an agent, watch checks, merge; **"Continue with another agent"** starts a session with a different agent using recent context — [README](https://github.com/superset-sh/superset/blob/main/README.md).
- **Claude Code desktop**: click a diff line to comment and send to the agent; "Review code" button has Claude examine the diff and leave comments; `/code-review` adds a review card with "Apply fixes" (third-party guides) — [developertoolkit.ai](https://developertoolkit.ai/en/claude-code/build/desktop-app/), [agentskillshub](https://agentskillshub.dev/guides/claude-code-desktop-parallel-sessions/).
- **Claude Code desktop preview**: Browser pane starts the dev server from `.claude/launch.json`; Claude can screenshot, click and inspect the DOM (third-party) — [agentskillshub](https://agentskillshub.dev/guides/claude-code-desktop-parallel-sessions/).
- **Vibe Kanban**: inline diff comments sent to the agent; built-in browser with devtools, inspect mode, device emulation; PRs with AI-generated descriptions; "Open in VSCode" (also remote SSH) — [README](https://github.com/BloopAI/vibe-kanban).
- **Nimbalyst**: diffs rendered inside the document, step through each edit to accept/reject, annotate; AI-drafted commits; mobile swipe-to-approve diffs — [GitHub](https://github.com/nimbalyst/nimbalyst).
- **Zed**: "Review Changes" (shift-ctrl-r) opens a multibuffer with accept/reject per hunk or all — [Zed docs](https://zed.dev/docs/ai/agent-panel).
- **Codex app**: review pane shows files changed, commands run and test results; changes wait in a queue for approval before touching local git (third-party); **Hand off** moves a thread and its code between Local and Worktree so you can review in your usual editor/dev server; fails if both target the same branch; gitignored files don't transfer — [Daniel Vaughan](https://codex.danielvaughan.com/2026/04/08/codex-desktop-automations/), [Codex worktree lifecycle](https://codex.danielvaughan.com/2026/04/11/codex-app-worktree-lifecycle-local-environments/).
- **Codex Actions**: shortcut buttons in the top toolbar that run in the integrated terminal scoped to the worktree — [Daniel Vaughan](https://codex.danielvaughan.com/2026/04/11/codex-app-worktree-lifecycle-local-environments/).
- **Conductor Spotlight** (0.55.0, `spotlight_testing = true`): on every change, creates a checkpoint commit and checks it out in the *repo root*, so you test the agent's work in your main checkout (with its running dev server/IDE) — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Conductor run scripts** `scripts.run.<id>` triggered with ⌘R, `run_mode` concurrent/nonconcurrent; stop = SIGHUP, 200 ms, SIGKILL — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Claude Squad**: `s` commits and pushes the branch; `c` commits and pauses — [README](https://github.com/smtg-ai/claude-squad). **uzi** `checkpoint` commits an agent's work and rebases into your current branch; `run` runs a command in all sessions; `broadcast` sends a message to all sessions — [uzi README](https://github.com/devflowinc/uzi).

### Inferences (ideas for bode)
- **Diff tab with line comments → Claude**: bode has claude/terminal/editor tabs; a "diff" tab where selecting lines and typing a note pastes a formatted block (`file:line` + snippet + note) into the Claude terminal via herdr input is the single highest-value missing feature. Add "next comment"/J-K file nav, hide whitespace.
- **GitLab MR threads → Claude**: bode already counts MR threads in Radar. Add "Enviar threads abertas pro Claude" (Conductor reads review threads; T3 has "fix failing checks"). Similarly "pipeline falhou → mandar log pro Claude" chip.
- **MR page in-app**: pipeline status, unresolved threads, approvals, merge/automerge (GitLab "merge when pipeline succeeds"), edit title/description. Shortcuts: create MR, commit+push, pull main.
- **Spotlight-like "testar no checkout principal"**: on Windows, ports/IIS/DB config often live in the main checkout; checking out the worktree's commit in the root (or a fixed "preview" worktree) avoids per-worktree environment setup.
- **Per-repo run actions** (Codex Actions / Conductor ⌘R): buttons for "build", "test", "dev server" defined in a repo config, run in a terminal tab of the task.
- **Broadcast** (uzi) to several tasks: e.g., "rebase on main" to all dev tasks.
- **"Continuar com outro agente / handoff"**: start a fresh Claude in the same worktree seeded with a summary — useful when context is exhausted.

### Gaps
- No primary doc for Claude Code desktop's diff/preview features (only third-party). No details on how Conductor formats comment attachments in the prompt.

## Q3. Worktree lifecycle: creation, setup scripts, port/env isolation, cleanup, archive, restore

### Takeaway
Mature tools codify the lifecycle in a repo config file with setup / run / archive scripts, inject env vars (workspace name/path/port), copy gitignored files (.env*) into new worktrees, allocate a port block per worktree, auto-commit uncommitted work on archive, and garbage-collect old worktrees with snapshot-restore. Port/DB conflicts and env bootstrapping remain the #1 user friction.

### Cited Findings
- **Conductor config**: `.conductor/settings.toml` (older `conductor.json` legacy), layered user/repo/local/managed(org). Keys: `scripts.setup` (re-runnable), `scripts.run.<id>`, `scripts.archive`, `scripts.auto_run_after_setup` — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270), [codepick](https://codepick.dev/en/guides/conductor-build-intro/).
- **Conductor env vars**: `CONDUCTOR_WORKSPACE_NAME`, `CONDUCTOR_WORKSPACE_PATH`, `CONDUCTOR_ROOT_PATH`, `CONDUCTOR_DEFAULT_BRANCH`, `CONDUCTOR_PORT`, `CONDUCTOR_IS_LOCAL`, `CONDUCTOR_SESSION_ID`. **`CONDUCTOR_PORT`..`CONDUCTOR_PORT+9` = 10 ports per workspace** — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Conductor file seeding**: gitignored files matching `.worktreeinclude` or `file_include_globs` are copied; default `.env*` — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Conductor workspace creation**: worktree at `~/conductor/workspaces/<repo>/<workspace>`, names are cities ("warsaw-v2"); branch created from base after `git fetch origin`; first chat asks the agent to rename the branch; monorepos use `git sparse-checkout`; one branch per workspace — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Conductor archive**: runs archive script, deletes directory, **saves uncommitted changes as a commit** (0.44.0); options `git.delete_branch_on_archive`, `git.archive_on_merge`; search can filter to archived only; agents themselves can archive chats/workspaces — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270), [changelog](https://www.conductor.build/changelog).
- Conductor guidance: 3–5 parallel workspaces is the sweet spot (secondary) — [codepick](https://codepick.dev/en/guides/conductor-build-intro/). A third-party review names workspace bootstrapping as the main friction — [madewithlove via infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Codex app**: worktree from the selected branch, **detached HEAD by default**; optional local environment whose setup script runs in the new worktree (common `.codex/setup.sh` installing deps + copying env files); worktrees under `$CODEX_HOME/worktrees` — [Daniel Vaughan](https://codex.danielvaughan.com/2026/04/11/codex-app-worktree-lifecycle-local-environments/).
- **Codex cleanup policy (official docs)**: keeps the **15 most recent** Codex-managed worktrees by default (configurable / can disable); never auto-deletes if a pinned conversation is tied to it, the thread is in progress, or it's a "permanent worktree"; **snapshots work before deleting and offers "restore" when you reopen the old conversation** — [developers.openai.com/codex/app/worktrees](https://developers.openai.com/codex/app/worktrees), [learn.chatgpt.com](https://learn.chatgpt.com/docs/environments/git-worktrees).
- **Cursor**: keeps 25 worktrees per machine, shared across workspaces, older ones cleaned on an interval (third-party citing docs) — [pachat](https://pachat.ai/blog/cursor-multi-agent).
- **Claude Code desktop**: Worktree toggle off by default; worktrees in `<project>/.claude/worktrees/`, location and branch prefix configurable; archiving removes the worktree and can discard uncommitted changes; **auto-archive after PR merge/close** (opt-in, only finished local sessions) (third-party) — [agentskillshub](https://agentskillshub.dev/guides/claude-code-desktop-parallel-sessions/), [explainx](https://explainx.ai/blog/claude-code-desktop-parallel-sessions-sidebar-worktrees-nested-sessions-guide-2026).
- **uzi**: `uzi.yaml` with `devCommand` (uses `$PORT`) and `portRange` (e.g. `3000-3010`); starts a dev server per agent — [uzi README](https://github.com/devflowinc/uzi).
- **Paradev**: does not assign port ranges; shows listening ports per workspace and opens them in the in-app browser; setup script gets `SUPERSET_WORKSPACE_PATH` — [README](https://github.com/superset-sh/superset/blob/main/README.md).
- **infinitus clone**: per-worktree ports `T3CODE_PORT`, `T3CODE_PORT_END`, range 10000–29999 — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Nimbalyst**: worktree is opt-in per session (one click) so light sessions share the main tree — [nimbalyst.com](https://nimbalyst.com/crystal/).
- **Vibe Kanban**: orphan/expired workspace worktrees cleaned automatically (`DISABLE_WORKTREE_CLEANUP` to turn off) — [README](https://github.com/BloopAI/vibe-kanban).
- **Sculptor**: containers instead of worktrees for safety and isolation — [Imbue blog](https://imbue.com/blog/sculptor-announce).

### Inferences (ideas for bode)
- **`.bode.toml` per repo** (or in bode's repocfg) with `setup`, `run.<name>`, `archive` scripts and `include_globs` (default `.env*`, `appsettings.Development.json`, `*.user`, etc. — relevant for .NET on Windows). Run setup in a terminal tab of the task so failures are visible; notify on script failure.
- **Env injection**: `BODE_TASK_KEY` (Jira key), `BODE_WORKTREE`, `BODE_ROOT`, `BODE_PORT` with a 10-port block per task; show ports in the task header with "open in browser".
- **Archive = safe**: auto-commit (or `git stash`-like ref) uncommitted changes before removing the worktree; **archive on MR merge** option; **restore archived task** (recreate worktree from the saved ref). Codex's "snapshot then delete, restore on reopen" + cap of N worktrees is a good model for disk on Windows.
- **Protect** from cleanup: tasks with running Claude, pinned tasks.
- Detached-HEAD-by-default is NOT a fit for bode (tasks map to MR branches), but **branch naming from Jira key + slug** is.
- Sleep workspace (bode already has) ≈ Claude Squad pause (`c` commit and pause / `r` resume).

### Gaps
- No found Windows-specific guidance (long paths, file locks during worktree removal) from any of these tools — all Conductor/Paradev are Mac-first.

## Q4. Notifications and attention

### Takeaway
Best-in-class: native OS notifications per reason (finished / needs permission / question / plan review / script failed), titled with the workspace name, click-to-open the session, per-workspace badge, "dismiss all", sounds with a test button and colour-blind palettes, and suppression when the agent is already visible.

### Cited Findings
- **Conductor**: notifications for completion, tool permission (0.45.0), questions and plan review (0.28.7), script failure; clicking opens the session (0.78.0); title = workspace name (0.77.0); one Dock badge per workspace; completion sounds (transit-themed) with a test button; colour-blind palettes (0.52.0, 2026-05-07) — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270). "Dismiss all" and completion notifications for every local workspace — [changelog](https://www.conductor.build/changelog).
- **Paradev**: chime when an agent finishes; dock badge when one needs attention; mobile dot for permission needed — [README](https://github.com/superset-sh/superset/blob/main/README.md).
- **Zed**: configurable alert when the agent is waiting; **alerts fire only when the agent's status isn't visible in the active window**; native OS notifications since v1.32 — [Zed docs](https://zed.dev/docs/ai/agent-panel), [aicrier](https://aicrier.com/post/ssgy1o4fdvacw25zsx7s).
- **Warp**: notifies when an agent needs permission or diff approval; works with Oz, Claude Code, OpenCode; in orchestration, in-app notifications fire only on the parent conversation — [Warp notifications](https://docs.warp.dev/agent-platform/local-agents/agent-notifications), [Warp orchestration](https://docs.warp.dev/platform/orchestration/).
- **Nimbalyst**: iOS push when an agent waits for input; reply by text or voice from phone and the agent resumes — [GitHub](https://github.com/nimbalyst/nimbalyst).
- **infinitus** cloned "Desktop OS notifications and Dock badge per waiting reason" and "per-thread limit marker in sidebar" — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Deep links**: `infinitus://thread/<env>/<thread>` and `infinitus://new?project=&prompt=` — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).

### Inferences (ideas for bode)
- bode only flashes the taskbar. Add **Windows toast notifications** (WinRT ToastNotification) with the task title (Jira key + summary), reason, and click-to-focus that task; **taskbar overlay badge** with count of tasks needing you; optional sound per reason with test button; suppress when the task is already focused; "dispensar todas".
- **Deep link `bode://task/<id>`** and `bode://new?jira=KEY` so toasts, Jira, and GitLab comments can open tasks directly.
- **Summary of what the agent did** on finish (Conductor/Codex review pane): a one-line summary + diff stat in the toast and Radar row. Could be generated from the Claude transcript's last message.

### Gaps
- No tool found that does digest/batched notifications (e.g., "3 agents finished in the last 10 min"); no data on notification fatigue settings beyond per-reason toggles.

## Q5. Cost/usage/limits, checkpoints/undo, prompt templates, multiple agents on the same task, queueing/steering

### Takeaway
Usage is surfaced per session (hover cards, sort by cost, per-thread limit marker, "usable again at"), checkpoints are private git refs taken before each turn with "rewind chat only" vs "also reset files", and best-of-N exists (Cursor, uzi, Crystal/Nimbalyst compare) but is buggy/rarely loved. Message queue vs steer while the agent works is an active design area.

### Cited Findings
- **Conductor usage**: shows when Claude becomes usable again after a limit; usage on hover cards; Codex auto-retries on rate limits (0.84.0); sort workspaces by cost — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270), [changelog](https://www.conductor.build/changelog).
- **Paradev Usage page** for supported agents — [README](https://github.com/superset-sh/superset/blob/main/README.md). **Devin** ACU usage via `/usage` — [Devin changelog](https://docs.devin.ai/desktop/changelog).
- **Conductor checkpoints**: private git refs before each agent response; revert deletes messages from that turn onward and reverts files; since 0.83.0 "reset chat" rewinds chat only by default with an "Also reset files" checkbox; Codex checkpoints added 2026-03-24 — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270), [0.44.0](https://www.conductor.build/changelog/0.44.0-new-sidebar-rebuilt-composer-codex-checkpoints).
- **infinitus**: chat-only rewind and **fork from checkpoint**; per-project prompt snippets in `t3.json` — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- **Queue vs steer**: Conductor 0.54.0 rebuilt the queue (edit/delete/send any queued message, partial messages preserved); later removed queuing so messages sent while working *steer* the agent; later still queued messages wait until fully idle — [0.54.0](https://www.conductor.build/changelog/0.54.0-new-queue-diff-diffs), [changelog](https://www.conductor.build/changelog).
- **Permissions**: Conductor tool approvals opt-in (0.45.0), experimental auto mode auto-approves safe actions (0.70.0); approval keys ↩ approve, ⌫ deny, ⌘⇧⌫ cancel — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270). Claude Squad `--autoyes`; uzi `auto` confirms trust dialogs/continuations — [claude-squad](https://github.com/smtg-ai/claude-squad), [uzi](https://github.com/devflowinc/uzi).
- **Best-of-N**: Cursor `/best-of-n` runs the same task across models in separate worktrees side by side; forum bug: sometimes ran as a single agent with no worktrees, model names ignored — [agentpatterns](https://www.agentpatterns.ai/tools/cursor/agents-window/), [Cursor forum bug](https://forum.cursor.com/t/best-of-n-does-not-run-parallel-model-worktrees-falls-back-to-single-agent/156550). uzi `prompt --agents claude:3,codex:2` — [uzi](https://github.com/devflowinc/uzi). Crystal/Nimbalyst "test, compare approaches" — [stravu/crystal](https://github.com/stravu/crystal).
- **Profiles**: Claude Squad `profiles` array in `~/.claude-squad/config.json` with picker in the new-session overlay — [claude-squad](https://github.com/smtg-ai/claude-squad).
- **Automations**: Codex scheduled background tasks (skip if app not running); Devin Automations — [Daniel Vaughan](https://codex.danielvaughan.com/2026/04/08/codex-desktop-automations/), [Devin changelog](https://docs.devin.ai/desktop/changelog).
- **Amp handoff**: `/handoff` with a goal starts a new thread with relevant context; threads referenced by `@T-id` — [Amp](https://ampcode.com/news/ask-to-handoff), [Tessl](https://tessl.io/blog/amp-retires-compaction-for-a-cleaner-handoff-in-the-coding-agent-context-race).

### Inferences (ideas for bode)
- bode already tracks "usage limit" in Radar. Add **"volta às HH:MM" countdown** on the row and in a status bar, and per-task token/cost from Claude transcripts (`~/.claude/projects/*.jsonl` usage fields) — "sort by cost" in Desempenho.
- **Checkpoints**: Claude Code has its own `/rewind`; bode can add a cheap safety net — `git stash create`/private ref (`refs/bode/checkpoints/<task>/<n>`) on each "Claude finished" event, with "voltar arquivos para checkpoint" in the task menu.
- **Prompt snippets per repo/category**: e.g., for "review" tasks: "Revise o MR !N focando em…"; for "ticket": "Leia a issue KEY e proponha plano". Insert with a hotkey into the Claude tab.
- **Compare (best-of-2)** on a Jira task: spawn two worktrees `KEY-a`/`KEY-b` with the same prompt; side-by-side diff stat; keep one, archive other. Low priority given reports of low value/bugs and limited review bandwidth.
- **Scheduled automations** fit Pendências: e.g., every morning, a Claude checks new MR comments/pipelines and proposes actions.

### Gaps
- No found tool that shows Claude subscription (Max) 5-hour window remaining across sessions with precision; Conductor shows "usable again" only.

## Q6. What users praise and complain about

### Takeaway
Praise centres on isolation + in-app review loop (Conductor), lightweight terminal flow (Claude Squad). Complaints: review is the real bottleneck (humans handle ~2–5 parallel streams), environment bootstrapping/ports/DBs/secrets in worktrees, Mac-only/closed tools, tool churn/shutdowns, and flaky features (best-of-n).

### Cited Findings
- "Review is the biggest bottleneck"; context switching beyond ~2 threads is untenable for in-depth review; parallel agents work only with tight contracts (scoped task, invariant tests, small diff) — [HN: parallel coding agent lifestyle](https://news.ycombinator.com/item?id=45489884), [HN: Show HN Agentastic](https://news.ycombinator.com/item?id=46501758).
- Worktrees make copying secrets hard and ports conflict; shared databases and migrations were the real blocker; "git worktrees are global mutable state"; local RAM is the limit — [HN: Parallel agents in Zed](https://news.ycombinator.com/item?id=47866750).
- Reviewer fatigue as agents flood PRs (Ask HN 2026) — [HN](https://news.ycombinator.com/item?id=50059523). Vendor advice: start only as many sessions as you can review — [Nimbalyst blog](https://nimbalyst.com/blog/reviewing-ai-agent-code-without-burning-out/).
- Conductor praised as the polished Mac pick with strong diff/PR/review flow; drawbacks: closed source, Mac-only, cost multiplies per agent. Claude Squad: leanest terminal option. Crystal now dated — [Munder Difflin](https://munderdiffl.in/blog/claude-code-orchestration-tools-compared/).
- Conductor: workspace bootstrapping is the main friction; local sessions end when the Mac sleeps or app closes — [infinitus#270](https://github.com/deathemperor/infinitus/issues/270).
- Worktree isolation "postpones the conflict; it does not solve it"; Claude desktop sidebar only shows worktrees it started (third-party) — [explainx](https://explainx.ai/blog/claude-code-desktop-parallel-sessions-sidebar-worktrees-nested-sessions-guide-2026).
- Warp users explicitly asked for a herdr-like persistent status panel with audible alerts — [warp#14118](https://github.com/warpdotdev/warp/issues/14118).
- Sculptor vs Terragon (vendor view): PR-only output is clunky for complex tasks; interactive collaboration is better — [Imbue](https://imbue.com/blog/sculptor-announce).

### Inferences (ideas for bode)
- bode's Radar addresses the true bottleneck (human attention) better than most; strengthen it with **review-load awareness**: show "N diffs esperando revisão" and soft-cap new tasks (warning when > configured parallel limit, e.g., 4).
- **Small-diff nudges**: show diff size on rows; flag tasks with very large diffs ("dividir?").
- Persisting sessions across reboot (bode task #7) is a differentiator vs Conductor where sessions die when the app closes.
- Windows + GitLab + Jira remains unserved by Conductor/Paradev (Mac-first, GitHub-first).

### Gaps
- No Reddit threads surfaced in search; habr hands-on review (6 tools) not fetchable. No quantitative satisfaction data for any tool.
