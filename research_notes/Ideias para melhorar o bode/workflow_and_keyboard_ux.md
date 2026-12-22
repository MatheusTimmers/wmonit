# Developer-workflow tools: GitLab MRs, Jira, task boards and keyboard-first UX — ideas for "bode"

> Method note: WebFetch could not reach docs.gitlab.com, graphite.com or docs.gitbutler.com from this sandbox (DNS blocked by session network policy), so findings come from search-result summaries and mirrors of GitLab docs. Every cited claim links the page the search surfaced. Items marked "(inference)" are my own suggestions or recollection, not verified in this session.

## 1. Inbox / triage: "what needs me" (review requests, mentions, failing pipelines, MR threads)

### Takeaway
The strongest pattern across Graphite, GitLab's MR homepage, GitLab To-Do and Superhuman: **put items in a small number of fixed, named sections ordered by "whose move is it", count outstanding items (not just unread), and give each item one-key actions: done, snooze, open**. bode already has the data (own MRs, MRs to review, badges). What it lacks is a single prioritized "Precisa de mim" queue that can be cleared item by item.

### Cited Findings
- Graphite's PR inbox has six default sections: "Needs your review", "Approved", "Returned to you", "Merging and recently merged", "Drafts", "Waiting for review". Sections can be edited (gear icon), reordered by dragging, and custom sections with their own filters can be created and shared with the team — [Graphite docs: use PR inbox](https://www.graphite.dev/docs/use-pr-inbox); [Graphite: customize PR inbox](https://graphite.com/docs/customize-pr-inbox.md)
- Graphite inbox only shows PRs from the user's "default repositories". Others can be opened but stay out of the inbox. There is also a Slack integration for review requests — [Graphite docs](https://graphite.com/docs/use-pr-inbox)
- A community Raycast extension exposes the Graphite inbox from the launcher, which shows that "inbox in a command palette" is a pattern people use — [Raycast: Graphite](https://www.raycast.com/michalzuch/graphite)
- GitLab's **Merge requests homepage** (introduced 17.9 behind the `merge_request_dashboard` flag, on by default in 18.2) has two views. **Workflow** groups MRs by review stage and puts "needs your attention" first, whether you are author or reviewer. **Role** separates "authored by me" from "reviewing". Tabs: Active, Merged (last 14 days where you were assignee or reviewer), Search — [GitLab 18.2 release notes](https://docs.gitlab.com/releases/18/gitlab-18-2-released/); [MR homepage docs mirror](https://mbees.med.uni-augsburg.de/gitlab/help/user/project/merge_requests/homepage.md); [Tutorial mirror](https://gitlab-docs-d6a9bb.gitlab.io/ee/tutorials/merge_requests/homepage.html)
- GitLab reviewer workflow: the "Assign reviewers" drawer is on by default in 18.1. A reviewer who **requested changes** must re-review and approve before the MR can proceed. 18.6 added a "Show your drafts" preference and lets **Approve** submit pending review comments — [MR reviews docs mirror](https://gilsay.physics.gla.ac.uk/gitlab/help/user/project/merge_requests/reviews/_index.md); [18.x mirror](https://fs.physik.kit.edu/gitlab/help/user/project/merge_requests/reviews/_index.md)
- GitLab **To-Do List** triggers: an issue or MR is assigned to you; a review is requested; you are @mentioned in a description or comment (issue, MR, epic, commit, design); **the CI/CD pipeline of your MR fails** — [GitLab To-Do docs mirror](https://gitlab-docs-d6a9bb.gitlab.io/ee/user/todos.html); [Duke mirror](https://git.math.duke.edu/gitlab/help/user/todos.md)
- GitLab To-Do **snooze** (since 17.9): pick a date and time or a preset ("For one hour", "Until later today" = +4h). Snoozed items return automatically, have their own "Snoozed" tab, and can be un-snoozed early — [same mirrors](https://gitlab-docs-d6a9bb.gitlab.io/ee/user/todos.html); [MergeBell guide](https://mergebell.app/blog/gitlab-todo-list-guide/)
- Third-party tools already map GitLab "review requested" and "pipeline failed" to-dos into their own queues, a sign the To-Do API is a usable source of "what needs me" — [ladrok/bot-dot #1957](https://github.com/ladrok/bot-dot/issues/1957); [loom PR #226 "GitLab queue reasons: assigned, mentions and my own MRs"](https://github.com/gsuquet/loom/pull/226)
- Linear **Triage** is a special per-team inbox. Chosen members can be notified about new issues or auto-assigned. Third-party lists report single-key triage actions (P priority, A assign, S status, L label) and `G` then `I` to go to the inbox — [Linear docs: Triage](https://linear.app/docs/triage?noRedirect=1); [faqlens (unofficial)](https://faqlens.pages.dev/products/linear/)
- Superhuman Split Inbox: a few stable streams (Important/Other, team, VIP, custom). The **count is total outstanding, not unread**, which pushes toward "inbox zero". Core keys reported: `E` done/archive, `S` snooze, Cmd+Enter send. One guide warns that every extra split is another place to check, so keep few of them — [Blake Crosley: Superhuman design guide](https://blakecrosley.com/guides/design/superhuman); [Superhuman wiki entry](https://ai.miraheze.org/wiki/Superhuman); [Arman: use Superhuman like a semi-pro](https://writing.arman.do/p/superhuman) (all unofficial)

### Inferences
- **"Precisa de mim" queue for bode** (inference): merge GitLab `/todos` (review requested, mentioned, build_failed, assigned), unresolved threads on own MRs where the last note is not mine, MRs "returned to me" (changes requested), and Jira issues assigned to me with status changes. Order by "my move" first (Graphite/GitLab Workflow view). Fixed sections: *Revisar* · *Voltou pra mim* · *Pipeline falhou* · *Menções* · *Aguardando outros* · *Pronto pra merge*.
- **One-key actions per row** (Superhuman/Linear): `Enter` open in-app, `o` open in browser, `e` done (marks the GitLab to-do done via API), `s` snooze (local, presets +1h / later today / tomorrow 9h / Monday, mirroring GitLab 17.9), `t` start task (worktree + Claude), `y` copy link, `u` undo last action.
- Show the **outstanding count** in the window title or tray, not an unread count.
- Repository scope like Graphite's "default repositories", so noisy projects stay out.
- GitLab's To-Do API "mark as done" (`POST /todos/:id/mark_as_done`) keeps bode and the web UI in sync (inference from memory of the API; not fetched this session).

### Gaps
- Could not fetch Graphite's inbox docs directly, so the exact filter set and keyboard shortcuts for Graphite's inbox are unverified.
- Linear's official shortcut list was not fetched; single-key triage shortcuts come from unofficial lists that disagree in places.

## 2. Diff viewing and code review inside a desktop app

### Takeaway
GitLab Workflow for VS Code shows that reading MR diffs with **inline comment threads**, replying and approving inside an editor-like app is expected. Its known gaps (no batched review, alphabetical file list, side-by-side only in a fork) are openings for bode. GitButler-style hunk lanes and lazygit-style line staging are the reference for local diffs. The AI angle: send selected review threads to the task's Claude session as a fix-it prompt.

### Cited Findings
- GitLab Workflow for VS Code lets you review, comment on and approve MRs without leaving VS Code. Opening an MR shows diffs with **diff comments inline**, plus an **alphabetical list of changed files**. You can start discussions and edit or delete your own comments — [GitLab docs: VS Code extension](https://docs.gitlab.com/editor_extensions/visual_studio_code/index.html); [mirror](https://microfluidics.utoronto.ca/gitlab/help/editor_extensions/visual_studio_code/_index.md)
- A 2026 article reports the GitLab extension **does not support batched reviews** (each comment posts immediately), and approving is done from the command palette — [DEV: How to Review Pull Requests in VS Code (2026)](https://dev.to/rahulxsingh/how-to-review-pull-requests-in-vs-code-2026-3fga) (secondary source)
- The unofficial fork "Review for GitLab" adds a **side-by-side diff**, pasting images into comments and MR branch checkout — [GitHub: tranphucbol/review-for-gitlab](https://github.com/tranphucbol/review-for-gitlab); [Marketplace](https://marketplace.visualstudio.com/items?itemName=tranphucbol/review-for-gitlab)
- GitLab 18.6: "Approve" can submit pending review comments, so a draft review and its approval go in one step — [MR reviews mirror](https://fs.physik.kit.edu/gitlab/help/user/project/merge_requests/reviews/_index.md)
- GitButler: several branches applied to one working directory at the same time, each shown as a **vertical lane**. You **drag hunks/changes between lanes** to commit them to different branches. Independent branches are "virtual", dependent ones are "stacked". A virtual branch is disposed of automatically once integrated upstream — [GitButler docs: overview](https://docs.gitbutler.com/overview); [virtual branches](https://docs.gitbutler.com/features/branch-management/virtual-branches); [branch lanes (docs repo)](https://github.com/gitbutlerapp/docs/blob/master/docs/features/virtual-branches/branch-lanes.md)
- GitButler caveat: you cannot mix virtual branches with normal git branch commands. It keeps an "integration commit" so other tools still work — [GitButler: integration branch](https://docs.gitbutler.com/features/virtual-branches/integration-branch); [Better Stack guide](https://betterstack.com/community/guides/tools/git-workflows-gitbutler/)
- GitButler has an **Undo Timeline** (GUI and CLI) that logs every operation and lets you revert any of them (`but oplog` / `but undo`; some blogs spell it `but ops`). It has built-in AI for commit messages, branch names and PR descriptions. It authenticates to GitHub, **GitLab** or Bitbucket to open and update PRs/MRs, list branches and get CI status — [GitButler README](https://github.com/gitbutlerapp/gitbutler); [recca0120 2026 review](https://recca0120.github.io/en/2026/04/17/gitbutler-modern-git-client/)
- GitButler integrates with **Claude Code through hooks** (reported: `but claude pre-tool`, `post-tool`, `stop`) that auto-commit agent edits into branches. A DEV post says the hooks tie one session to one branch, so they taught Claude the `but` CLI through a skill instead, as an alternative to **worktrees** for parallel agents — [DEV: We ditched worktrees for Claude Code](https://dev.to/maverickdotdev/we-ditched-worktrees-for-claude-code-heres-what-we-use-instead-5b22); [agentskills.so GitButler skill](https://agentskills.so/skills/aheritier-boost-your-ai-gitbutler)
- lazygit: line-level staging (`v` to select lines), `z` undo, `/` filter any list, `?` per-panel keybinding help. Supports custom pagers (delta, difftastic) and worktrees — [Ubuntu manpage](https://manpages.ubuntu.com/manpages/resolute/man1/lazygit.1.html); [Hivebook lazygit v0.61 summary](https://hivebook.wiki/wiki/lazygit-v0-61-terminal-ui-for-git-5-panels-modal-keybindings-interactive-rebase-line-hunk-staging-custom-commands-custom-pagers-delta-difftastic-worktrees-github-pr-integration-via-gh-cli-config-yml-layers-and-what-changed-v0-55-v0-61)

### Inferences
- **MR review screen in bode** (inference): left = file tree grouped by directory with per-file "viewed" checkbox (sort by directory, not alphabetically; GitLab VS Code uses a flat alphabetical list); right = diff with a **unified / side-by-side toggle** (`s`) and threads inline. `n`/`p` next/previous file, `]`/`[` next/previous unresolved thread, `r` reply, `R` resolve.
- **Batched review** (the gap in GitLab VS Code): store comments locally as drafts, then submit them with "Aprovar" or "Pedir mudanças". GitLab has a draft notes API (`/merge_requests/:iid/draft_notes` plus `bulk_publish`) — inference, verify.
- **"Mandar pro Claude"**: on own MRs, select unresolved threads, press a key, and bode formats them (file:line, diff hunk, comment text) into a prompt for the task's Claude session in its worktree. After the fix, offer to reply "feito em <sha>" and resolve the thread. This is the most distinctive feature bode can have versus the web UI.
- **Pre-push local diff**: show the worktree diff (staged/unstaged, hunk-level stage/discard as in lazygit) before "push + abrir MR", with an AI-generated MR title and description as in GitButler.
- **Operation log + undo** (GitButler oplog, lazygit `z`): log bode's own actions (push, move Jira, mark to-do done, archive task) with an undo where the API allows (for example, moving the Jira issue back).
- Worktrees vs virtual branches: bode already uses worktrees per Claude session. GitButler's tradeoff (one working directory, no branch commands) shows worktrees remain the safer choice on Windows; no change recommended.

### Gaps
- No primary source fetched for GitLab's Discussions/Draft Notes REST endpoints this session (docs.gitlab.com blocked). Endpoint names in Inferences come from memory and must be checked.
- Fork and Sourcetree diff viewer specifics were not researched (budget). GitHub Desktop was also not covered.

## 3. Pipeline / CI status, retry, auto-merge

### Takeaway
GitLab renamed "merge when pipeline succeeds" to **"Set to auto-merge"** (16.0). The API flag `merge_when_pipeline_succeeds` is **deprecated since 17.11** and has known edge cases. bode should expose auto-merge as one key on a "ready" MR, show pipeline state as a badge with a retry action, and raise "pipeline failed" in the inbox (GitLab already does this as a to-do).

### Cited Findings
- In GitLab 16.0+, "Merge when pipeline succeeds" and "Add to merge train when pipeline succeeds" were renamed **"Set to auto-merge"** — [GitLab MR API docs](https://docs.gitlab.com/api/merge_requests/); [MWPS doc in gitlab repo](https://gitlab.com/gitlab-org/gitlab/-/blob/b9471e574f8d1d7dc93790e6a5b709ebaa4e3fb3/doc/user/project/merge_requests/merge_when_pipeline_succeeds.md)
- The `merge_when_pipeline_succeeds` parameter of the accept-merge endpoint is listed as **deprecated in GitLab 17.11** — [GitLab MR API docs](https://docs.gitlab.com/api/merge_requests/)
- Known API pitfalls: with the flag set and a pipeline that has **already failed**, the MR was merged anyway (race condition). With the flag set and **no pipeline**, the endpoint returns **405** — [gitlab-org/gitlab #26293](https://gitlab.com/gitlab-org/gitlab/-/work_items/26293); [gitlab-org/gitlab #355455](https://gitlab.com/gitlab-org/gitlab/-/issues/355455)
- A forum user reports `"auto_merge_strategy": "merge_when_pipeline_succeeds"` works but is undocumented. The GraphQL `mergeRequestAccept` mutation also worked on self-hosted 17.1.2 — [GitLab forum](https://forum.gitlab.com/t/how-to-toggle-merge-when-pipeline-succeeds-via-gitlab-api/15065)
- If someone adds a comment after auto-merge is set and before the pipeline ends, GitLab **blocks the merge until all threads are resolved**. When the pipeline fails, the author can **retry failed jobs** or push a fix, and a successful retry merges the MR — [MWPS docs mirror](https://repository.prace-ri.eu/git/help/user/project/merge_requests/merge_when_pipeline_succeeds.md); [diffblue mirror](https://github.com/diffblue/gitlab/blob/master/doc/user/project/merge_requests/merge_when_pipeline_succeeds.md)
- GitLab creates a to-do when "the CI/CD pipeline for your merge request fails" — [To-Do docs mirror](https://gitlab-docs-d6a9bb.gitlab.io/ee/user/todos.html)
- GitButler shows CI status per branch through its GitLab integration — [GitButler README](https://github.com/gitbutlerapp/gitbutler)

### Inferences
- **Pipeline badge** next to the existing MR badges (draft, conflicts, threads, approvals left): ● running / ✓ passed / ✗ failed (n jobs) / ⏸ manual. Expand to the job list. `Shift+R` retries failed jobs. A "copy failing job log tail" action can feed the job log to the Claude session ("conserta o pipeline"). Inference: the REST endpoints are `POST /projects/:id/pipelines/:pipeline_id/retry` and `POST /projects/:id/jobs/:job_id/retry`, and job logs come from `GET /projects/:id/jobs/:job_id/trace`; verify against the docs.
- **Auto-merge key** (`m` on a ready MR): call accept with `auto_merge=true` (the newer parameter; inference, verify) and fall back to the deprecated flag on older self-hosted versions. Before calling, check that a pipeline exists to avoid the 405, and that the head pipeline has not failed (the race bug).
- Badge state "auto-merge armed" plus a warning when a new thread blocks it (GitLab's documented behaviour).
- Desktop notification only on transitions that need action: my pipeline failed, my MR became mergeable, my MR merged, review requested.

### Gaps
- Pipeline retry, jobs and discussions endpoints were not confirmed against live docs this session (docs.gitlab.com unreachable).
- Not researched: merge trains, and how Graphite's merge queue shows status.

## 4. Command palette, quick switcher, cheat sheet, vim-like navigation

### Takeaway
Every keyboard-first tool studied (Linear, Superhuman, Raycast, PowerToys Command Palette, lazygit, jira-cli) has the same core: **one palette (Ctrl+K) that fuzzy-searches both actions and entities, shows each action's shortcut next to it (so users learn the keys), a searchable `?` cheat sheet, `/` to filter any list, and j/k navigation**. Adding Ctrl+K to bode is the single highest-leverage UX change.

### Cited Findings
- Linear calls its command menu (Cmd/Ctrl+K) "one of the core components of Linear": it runs any command in a few keystrokes and searches issues, views, actions and settings. `?` opens the shortcut list, which was redesigned and made **searchable** in 2021. `C` creates an issue from anywhere — [Linear changelog 2019-12-18: new command menu](https://linear.app/changelog/2019-12-18-new-command-menu); [Linear changelog 2021-03-25: keyboard shortcuts help](https://linear.app/changelog/2021-03-25-keyboard-shortcuts-help); [fastshortcuts (unofficial)](https://fastshortcuts.com/shortcuts/linear/)
- Linear uses **two-key "go to" sequences** (`G` then `I` inbox, `G` then `A` all issues) — [faqlens (unofficial)](https://faqlens.pages.dev/products/linear/)
- Superhuman's palette **shows each command's shortcut**, so users learn the keys and stop needing the palette. Perceived speed comes from local caching, **optimistic updates** and fast key handling (one source cites a <100 ms response target) — [Blake Crosley: Superhuman — speed as the product](https://blakecrosley.com/guides/design/superhuman); [Superhuman wiki](https://ai.miraheze.org/wiki/Superhuman) (unofficial)
- PowerToys Command Palette 0.102: **fuzzy search over settings, extensions, commands, aliases and assigned shortcuts**, plus an optional "quick-access shelf" of pinned items under the search box (compact mode). 0.97: per-extension fallback ranking and Peek previews — [Microsoft devblog: PowerToys 0.102](https://devblogs.microsoft.com/commandline/powertoys-0-102-is-here-new-mouse-utilities-command-palette-improvements-and-much-more/); [AlternativeTo: PowerToys 0.97](https://alternativeto.net/news/2026/1/powertoys-0-97-brings-command-palette-ui-upgrade-new-cursorwrap-tool-and-cli-features)
- Raycast on Windows is "action-first": a found item exposes immediate actions (rename, delete, share) from the same window. Still in beta on Windows — [WindowsForum: Raycast on Windows](https://windowsforum.com/news/raycast-on-windows-a-keyboard-first-command-palette-for-fast-actions.395552/)
- A typical fuzzy-matching spec: subsequence matching with match highlighting, plus score bonuses for prefix and acronym matches — [travisgalloway/made #710](https://github.com/travisgalloway/made/issues/710) (generic spec, not a product)
- lazygit: number keys 1–5 focus panels, `?` shows the **current panel's** keybindings, `/` filters any list, the same key means context-specific things per panel (`d` discard/drop/delete), keybindings configurable in `config.yml` with conflicts detected at startup — [Ubuntu manpage](https://manpages.ubuntu.com/manpages/resolute/man1/lazygit.1.html); [adhdecode cheatsheet](https://adhdecode.com/cheatsheets/lazygit/); [toolsbase tutorial 2026](https://toolsbase.dev/en/blog/lazygit-getting-started)
- jira-cli (ankitpokhrel): interactive explorers for issues, epics and sprints with **j/k/h/l, g/G**. `jira issue move` without arguments opens an interactive status picker, or with `ISSUE "In Progress" --comment … -RFixed` for one shot. `jira issue list -q <JQL>`, `-a$(jira me)`. `jira sprint list --current`. One user reports `move` shows only part of the board's columns — [GitHub: ankitpokhrel/jira-cli](https://WWW.GITHUB.COM/ankitpokhrel/jira-cli); [issue #657](https://www.github.com/ankitpokhrel/jira-cli/issues/657); [author's intro](https://medium.com/@ankitpokhrel/introducing-jira-cli-the-missing-command-line-tool-for-atlassian-jira-fe44982cc1de)

### Inferences
- **Ctrl+K palette for bode** (inference), with one result list covering:
  - **Entities**: tasks, MRs (`!123`), Jira keys (`PROJ-45`), to-dos, repos. Typing a pattern like `PROJ-45` or `!123` jumps straight to it.
  - **Actions**: "Iniciar tarefa de…", "Push", "Abrir MR", "Mover Jira para…", "Novo to-do", "Abrir terminal", "Ir para Desempenho"…
  - **Contextual actions**: when an MR is selected, its actions rank first (Raycast's action-first model). `Tab` or `Ctrl+Enter` opens a secondary action list for the highlighted entity.
  - Show the shortcut on each row (Superhuman's teaching effect). Prefix modes: `>` commands only, `#` tags, `@` dates.
  - Rank by fuzzy score plus frecency (recently and often used items first).
- **Jira "move" as an inline picker** (jira-cli style): `Ctrl+K → mover → PROJ-45 → Em revisão`, with transitions fetched from `GET /rest/api/3/issue/{key}/transitions` (inference). Handle the jira-cli bug by showing every available transition, not only the board columns.
- **Cheat sheet**: `?` opens a searchable overlay **filtered by the current screen first** (lazygit per-panel help), with the global list below.
- **Navigation layer**: `j/k` up/down in every list, `g g`/`G` top/bottom, `/` filter, `Enter` open, `Esc` back. Linear-style `g` sequences (`g i` inbox, `g t` tarefas, `g d` desempenho) alongside the existing Ctrl+1..5.
- **Optimistic updates** (Superhuman): mark done or move Jira in the UI at once, sync in the background, show a toast with "desfazer" (`z`/`Ctrl+Z`) and roll back on API failure.
- **Global search** (Ctrl+Shift+F or inside the palette): search titles and descriptions across MRs, issues, to-dos and Claude session history.

### Gaps
- Official Linear and Superhuman shortcut references were not fetched. Key mappings come from unofficial lists.
- Not verified: Jira's newer UI keyboard shortcuts and its "quick search" behaviour (not covered).

## 5. Personal productivity metrics: meaningful vs harmful; visualizations for one developer

### Takeaway
The SPACE authors and DX Core 4 both say activity counts (PRs, commits, reviews) **must not be used alone, and not to rank individuals**. DX Core 4 says "diffs per engineer" should never be used at the individual level. For bode's "Desempenho" screen (including the comparison with a colleague), this argues for **reframing it as self-reflection on flow and waiting time, compared with your own past self, not with a colleague**.

### Cited Findings
- SPACE (Forsgren, Storey, Maddila, Zimmermann, Houck, Butler; ACM Queue/CACM 2021) has five dimensions: Satisfaction & well-being, Performance, Activity, Communication & collaboration, Efficiency & flow. Activity metrics (number of PRs, commits, code reviews) "should never be used in isolation either to reward or to penalize developers". They are error-prone and miss collaboration. A developer who optimizes only personal productivity may hurt the team's — [CACM: The SPACE of Developer Productivity](https://cacm.acm.org/practice/the-space-of-developer-productivity); [ACM Queue](https://queue.acm.org/detail.cfm?id=3454124)
- Commentary goes further: single activity metrics (commits, merged PRs, LOC, hours, editor time) are invalid as individual performance ratings, though useful signals in context — [AWS Builder Center](https://builder.aws.com/content/3LaIZfyZ9wy2ugQ6POAV4nJ3WgZ/stop-rating-engineers-by-commits-and-pull-requests-measure-outcomes-across-levels) (opinion)
- **DX Core 4** (Dec 2024; Noda, Tacho, with Forsgren, Greiler, Zimmermann) has four dimensions: **Speed** = diffs per engineer, "never to be used at the individual level"; **Effectiveness** = Developer Experience Index (14 survey items); **Quality** = change failure rate; **Impact** = % of time on new capabilities — [DX: Measuring developer productivity with the DX Core 4](https://getdx.com/research/measuring-developer-productivity-with-the-dx-core-4/); [Astek summary](https://pulse.astek.net/timeline/methodology/2024-12-dx-core-4-un-cadre-unique-pour-mesurer-la-productivite-des-developpeurs)
- DORA delivery metrics map to Core 4's Speed (throughput) and Quality (stability) dimensions — [DX blog: DORA metrics](https://getdx.com/blog/dora-metrics/)
- Skeptical view: LinearB argues Core 4 does not meaningfully advance beyond DORA/SPACE. The 3–12% efficiency gains are a vendor claim — [LinearB: DX Core 4 deep dive](https://linearb.io/blog/dx-core-4-deep-dive)

### Inferences
- **Keep (self-facing, flow-oriented)** (inference, grounded in SPACE's efficiency & flow dimension): my MR cycle time split into *coding → waiting first review → in review → waiting merge*; time-to-first-review I give others (a team-helpful metric); age of my open MRs and reviews pending on me; review rounds per MR; % MRs with a failed pipeline (a personal analogue of quality/CFR); **"focus" proxy** = days with a long uninterrupted Claude/terminal session, number of tasks switched per day (context switches).
- **Avoid or demote**: LOC, commit counts, raw "MRs merged" leaderboards. **The colleague comparison is the riskiest feature under SPACE/Core 4 guidance.** Suggest replacing it with "você vs. você (últimas 4 semanas)" or team median, or at least labelling it clearly as private context.
- **Visualizations for one person**: a weekly stacked bar of cycle-time phases (where the waiting is); a calendar heatmap of activity (GitHub-style) **without a score**; a sparkline per metric with the 4-week median; a "waiting on me" vs "waiting on others" over-time line; a list of the slowest MRs of the month with their dominant phase. A short private weekly self-check (1–5 satisfaction/energy) would add SPACE's S dimension cheaply.

### Gaps
- DORA 2025 "State of AI-assisted Software Development" report findings were not retrieved.
- GitLab contribution analytics, LinearB and Swarmia personal views were not researched in detail (budget). Their specific visualizations are unknown here.

## 6. Time tracking / daily standup generation from activity

### Takeaway
There is a crowded market of "standup from activity" tools (Jira Marketplace apps, git-log CLIs, MCP servers). They all produce **Yesterday / Today / Blockers** from commits, merged PRs/MRs, reviews and Jira transitions. bode already holds richer signals (tasks, Claude sessions, to-dos with @dates), so a local "Gerar daily" button is low-cost and differentiating.

### Cited Findings
- Auto Standup Bot (Atlassian Marketplace) turns **Jira activity plus optional GitHub commits/PRs** into a standup and posts it to Slack or Teams — [Atlassian Marketplace: Auto Standup Bot](https://marketplace.atlassian.com/apps/542311656/auto-standup-bot)
- Report Assistant generates daily standup from Jira activity and also weekly and monthly status reports. "Standup: Async Daily Standups for Jira" combines Jira activity with an AI summary — [Report Assistant](https://marketplace.atlassian.com/apps/1236233/report-assistant-daily-standup-status-reports-for-jira); [Standup Async](https://marketplace.atlassian.com/apps/110118182/standup-async-daily-standups-for-jira)
- Taskade's GitHub digest compiles yesterday's commits, merged PRs and code reviews into a morning summary — [Taskade](https://www.taskade.com/automate/github/daily-standup-digest)
- Gitstandup is an MCP server that summarizes git commit activity across multiple repos into standup notes. StandupBot is a CLI that reads recent commits and outputs **Yesterday / Today / Blockers**, with Slack/Jira templates and local-model support — [G2: Gitstandup](https://ai.g2.com/marketplace/tools/gitstandup); [DEV: StandupBot](https://dev.to/semtione/standupbot-8jn)
- DIY approach: `git log --since` combined with task-tracker data — [DEV: How I automated my standup meetings](https://dev.to/get_pieces/how-i-automated-my-standup-meetings-and-why-you-should-too-4aa8)

### Inferences
- **"Daily" button / Ctrl+K "Gerar daily"** (inference): collect since the last workday (skip weekends) commits in all task worktrees, MRs opened/merged/approved, reviews and comments made, Jira transitions, to-dos completed, Claude sessions with their task titles. **Today**: in-progress tasks plus to-dos with today's @date plus MRs waiting on me. **Blockers**: own MRs waiting for review > N days, failed pipelines, Jira issues in "Blocked". Output pt-BR markdown, copy to clipboard, optionally summarized by Claude.
- **Implicit time tracking**: bode knows when each task's Claude session or terminal was active. A per-task "tempo ativo" (no manual timer) could feed both the daily and an optional Jira worklog (`POST /rest/api/3/issue/{key}/worklog`, inference). Make it opt-in and private, given the SPACE cautions.
- **Weekly review**: the same generator over 7 days produces a "resumo da semana" for 1:1s.

### Gaps
- Did not verify the vendor tools' current features or pricing beyond search snippets.
- Not checked: whether GitLab's Events API (`/users/:id/events`) gives everything needed in one call (inference that it does for push, comment and MR events).

## Extra notes not fitting one question (Linear cycles, Graphite stacks, GitHub Desktop, Fork/Sourcetree)

- Not researched within budget: Linear Cycles (time-boxed iterations with auto-rollover of unfinished issues), Graphite stacked PRs (`gt` CLI) and AI reviewer, GitHub Desktop's changes and history UI, and Fork/Sourcetree diff viewers. My recollection (unverified this session): Linear Cycles auto-roll unfinished work into the next cycle and show a burn-up chart. Graphite shows the stack as a vertical list with per-PR CI and review state and can restack all descendants after a merge. Treat these as leads to verify, not findings.
- Network note for the report writer: docs.gitlab.com, graphite.com and docs.gitbutler.com could not be fetched from this sandbox. Claims about them rely on search-result summaries and on GitLab doc mirrors hosted by universities, which mirror older or newer versions of the official docs.
