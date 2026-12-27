---
name: review-theirs
description: >
  Review SOMEONE ELSE's Delphi/Pascal branch or merge request as the reviewer, and hand back
  ready-to-paste comments for the user to post themselves. Use whenever the user asks "revisa a
  branch do <nome>", "revisar o MR do fulano", "sou o revisor desse MR", "me da os comentarios pra
  colar no MR", "o que comentar nesse MR", "review this colleague's branch", "revisa o MR !123".
  Never posts, replies or resolves anything on GitLab. To review the user's own work use
  `review-mine`. `/review-theirs guia` → one-screen reading guide (order + edge questions, no verdict).
---

# Review — someone else's branch

The user is the reviewer here. Output is a list of **comments they will paste themselves**, with
the `file:line` each one anchors to.

**Never writes to GitLab.** No posting, no replies, no resolving, no approving — even when the
findings are obviously right and the API is available. The user decides what gets said and takes
the responsibility for it in front of the author.

## 0. Guide mode — `/review-theirs guia`

A reading guide for the user to review by hand; uses §1 (branch, base, MR threads, ticket) and
replaces §2–§5 when the argument is `guia`.

- One pass, no subagent, at most one screen
- Input: MR threads + ticket (§1 lookups), `review_map.py` output (a + b), and only the methods the map
  points to; `--callers` when a question needs the caller side. Never read the whole diff
- No verdict, no pastable comment, no claim of defect — questions with an anchor only
  - A premise inside a question is a claim too → anchor it or ask it ("A fila tem teto?", not
    "Fila sem teto.")

Output, in this order:

1. **Ask** — what the ticket asks, 2 lines; **how I would do it** — 3–5 lines, sketched from the ticket
   before reading the code
2. **Reading order** — by flow, not by size: map (f), methods chained in call order, from the
   trigger to the end (who calls → who is called; message post → its `Process*` handler)
   - One numbered chain per flow (e.g. save, load, fallback); `→` between the steps; each step =
     `nvim-open` link + one sentence
   - Untouched method that only links two changed ones (trigger, handler) → enters as a step, marked
     `(sem mudança)`
   - Chain unclear from the diff → `--callers` on the method; still unresolved → put it last, alone
3. **Edge questions** — 5–10, each one:
   - names something from the diff (field, call, queue, timer, message); a question that names
     nothing from the diff is dropped
   - ends with the `file:line` (`nvim-open`) where the answer is
   - already raised or answered in the MR threads → dropped
4. **Fora do mapa** — one line with the non-Pascal files of `git diff --stat` (`review_map.py`
   reads only Pascal sources); none → omit the line
5. **Parecer** — one line: the change against "how I would do it" (`igual` / `parcial` /
   `diferente`) and where it diverges; the same goes in `parecer` below

Then write the same guide to `review-guide.json` at the worktree root (outside the commit), and
regenerate the map (`review_map.py`, which writes `review-map.json`). The nvim panel
(`<leader>grm`) reads it: flows replace the automatic f) section, questions become q), ask/how on
top; `H` in the panel runs `review_report.py` → `review-report.html` (the architecture report)
- `{head: <full sha>, base, mr, ask, how, parecer, flows: [{name, steps: [{path, line, level, text}]}],
  questions: [{edge, path, line, text}], report}`; `path` relative to the repo; `level` 0 = step,
  1+ = `↳` branch; `mr` = `<repo>!<iid> · <title> · <author>`; `how` = the "how I would do it", written to follow "Eu faria" (`a consulta como ...`)
- `name` = the flow's subject (`Disparo da consulta`), not the method list; `text` = step's sentence
- `parecer: {veredito, texto, pontos: [{text, path, line}]}` — written after the steps, comparing the
  change with `how` (the approach, not its quality: no defect claims, those stay questions)
  - `veredito`: `igual` (same approach) / `parcial` (same idea, differs at some point) / `diferente`
    (another approach)
  - `texto`: 1–3 sentences, pt-BR, where it matches and where it diverges (`A correção do PickBackend
    é a mesma ideia...`)
  - `pontos`: each divergence, anchored (`path` relative to the repo, line checked with `sed -n`),
    written as the difference (`Você validaria e recusaria a config; aqui o ValidateWeights só é
    chamado`); `igual` → empty list
  - bode shows it on top of the guide ("Faz em parte como você faria")
- `report` — the change as a whole, for someone who never saw it; every claim traced in the code
  (same bar as a finding), every anchor checked with `sed -n <line>p`:
  - `title` (subject, pt-BR), `kind` (`funcionalidade`/`correção`/`refatoração`), `summary`
    (2–4 paragraphs: what it does, how it is triggered, what persists)
  - `lanes: [{id, name, kind: thread|externo|banco|registro|arquivo, note, role, path, line}]` —
    each thread/service/storage the change crosses
  - `sequences: [{name, note, steps: [{from, to, label, payload, reply, note, path, line}]}]` — one
    per flow, in order; `label` = the WM/call/HTTP, `payload` = record or key data; `from == to` =
    work inside the lane
  - `data: [{name, path, line, note, fields: [{name, type, where: banco|memória|..., new, note,
    source, source_path, source_line}]}]` — records/enums the change adds or extends (new fields only
    for an existing one); `source` = who fills the field (method + where the value comes from), anchored on the assignment line
  - `notes: [{title, text, path, line}]` — facts a reader must know (code left commented, contract
    change, data masking); no defect claims, those are questions
- Guide of another `HEAD` is ignored (map falls back to automatic flows and says so; the report
  warns) → rewrite it on each re-review

Edge reminder — a prompt for finding questions, not a form to fill; skip what doesn't apply:

| Edge | Ask about |
|---|---|
| Start | used before created (message, timer, event arriving before Create/ExecuteCreate ends) |
| Stop | what is pending (queue, posted message, timer, request in flight): processed, dropped, payload freed? |
| Stop order | senders stopped before what they write to is freed |
| Failure | exception in Create or mid-cycle: state left behind, who notices, does it repeat |
| Concurrency | new field touched by more than one thread; check-then-use against a Free |
| Failure return | caller of a `False`/`nil` result: who owns the payload |
| Limits | full queue, zero, timeout, unbounded growth |
| Day turn | clock reset at midnight, daily state |
| Reconnect | resend duplicates, stale state |
| Cutover | first run of the new version: new source empty/absent, old source still there — what loads, what gets overwritten, when it self-corrects |
| Rollback | back to the previous version after the new one ran: does the old version still read what the new one left (file rewritten/format, data only in the new source, registry/default written)? what is lost or wrong |

## 1. Get the branch, its real base, and the intent

```bash
git fetch <remote> <branch>
python ~/.claude/skills/mr-comments/scripts/mr_comments.py --branch <branch> --json
python ~/.claude/skills/jira-task/scripts/jira_task.py <ROT-XXXXX>
```

Both lookups come **before** reading a line of code. The MR gives:

- **`target_branch`** — the base for the diff.
- **Source** — the MR comes from the **author's fork**: `source_project_id` ≠ `target_project_id`
  (`mr_comments.py` doesn't return them → GitLab API `merge_requests/<iid>`). Branch pushed straight to
  `Roteamento/<repo>` → 🟠 general comment: reopen the MR from the fork and delete the branch there.
  Check again each re-review.
- **Replacement MR** (closed and reopened from the fork) → the review carries over only if the patch
  matches the last reviewed commit: `git range-diff` shows `=`, same tree (`<sha>^{tree}`), same
  base; open comments and the verdict move to the new MR.
- **`title` / `author`** — the heading of your report. The title (and the commit subject, which
  carries it) is also reviewed: it must name what the diff does, matching the ticket summary.
  Generic or wrong title → 🟡 general comment with a suggested name. Check again each re-review.
- **Tag** — the `ROT-XXXXX` in title, commit, `Closes` and headers must be the **task's** (branch name /
  Jira of the dev task), not the linked support ticket (chamado) it `attacks`. Mismatch → open the
  branch's Jira and confirm; wrong tag → 🟠 (title/commit/`Closes` in one general comment, headers in
  another). Noticing it in the coverage note is not enough.
- **`description`** — what the author says they did. A diff that doesn't match the description is
  itself a finding.
- **the existing threads** — what other reviewers already said. Do not restate a comment that is
  already on the MR; if a finding of yours is already covered, say so and move on.
  - Thread closed by the author's decision ("vai ser feito à mão", "aceito") → covered only if the
    answer closes the failure scenario; depends on an operational step (migration, insert, config,
    backup) → trace the state on the first run without that step and ask when it runs relative to
    the deploy; same for a rollback to the previous version
  - Description "Observações" admitting a loss → same check; admitted ≠ harmless

The Jira ticket gives the requirement the diff is supposed to satisfy — the key is usually the
branch name (`ROT-89048`), otherwise take it from the commit message or the MR title:

- **description** — the ask, in the reporter's words. Numbers, limits, field names and default
  values in a ticket are literal; a diff that contradicts one is a 🔴/🟠, not taste.
- **comments** — they routinely supersede the description. When they conflict, the comment wins,
  and say so in your report.
- **scope** — what the ticket did *not* ask for. Extra scope is worth a ❓, and something the
  ticket explicitly requested is never worth a "why did you do this".

No `JIRA_PAT` (exit `2`), no ticket, or an unreadable key: carry on without it and say in the
coverage note that you reviewed without the ticket.

Then the diff, from the **merge base** — never `HEAD~1`:

```bash
git diff $(git merge-base <remote>/<target> <remote>/<branch>)..<remote>/<branch>
```

`HEAD~1` would show only the last commit of a branch that may have twelve. If the MR can't be
found (no MR yet, or `mr-comments` exits `3`), ask the user for the target branch and carry on.

### Review map — before reading the diff

From the worktree root (checked out at the MR head):

```bash
python ~/.claude/skills/review-theirs/scripts/review_map.py [--base <merge-base>]
python ~/.claude/skills/review-theirs/scripts/review_map.py --callers <Classe.Metodo | arquivo:linha>
```

Writes `review-map.md` (`nvim-open` links), `review-map.qf` and `review-map.json` at the repo root,
outside the commit. In nvim `<leader>grm` runs it and opens the inline branch diff with the map
panel below (`lua/review_panel.lua`, from the JSON): moving in the panel follows in the diff, with
the step's sentence at the end of the line; `<CR>` focuses it; `x` marks read (progress per commit
in `review-progress.json`), `n` note, `c` turns the item into an unchecked block of the latest
`review-<iid>-R<n>.md`, `]]` next unread, `H` HTML report, `g?` help. `<leader>grC` → callers of
the method under the cursor (Trouble).

- **f) Fluxos** → one numbered path per flow, trigger → end; heading/panel group = the flow's
  subject (CamelCase/WM chunk repeated in its methods, e.g. `Bank Details`; none → first touched
  method without the verb): longest chain by call or posted message, the WM on the step that
  receives it (`⟵ WM_X`; the `case` dispatcher is not a step), `OnTimer := X` as `⟵ evento`
  - Trigger: up to 2 untouched hops above the root, through post → `case` to the poster; stops at
    an event handler (`Sender`); other callers → `↳ também chamado por`
  - Off-path calls → `↳` sub-item on the call/post line, with their subtree; leftover → next flow
  - Untouched trigger/handler/same-name delegate marked `(sem mudança)`. Source of the guide's
    reading order
- **a) Métodos tocados** → reading order, biggest logic change first: new unit = one line (read it
  whole); `mesmo corpo em +N` = copies (read one, diff the rest against it); `ciclo de vida` =
  Create/Destroy/Start/Stop/Execute*/timer, where the edges live; small / adjustment-only / noise
  summarized at the end (headers pass only for noise)
- **b) Sobras** → removed or renamed identifier still used → leftover use or comment to fix
- **`--callers`** → on demand, feeds the condition matrix (caller column). Matched by receiver type
  (local, parameter, field/property up the hierarchy, global, `TX(obj)`, `(obj as TX)`, `a.b.M`,
  `arr[i].M`), arity and visibility (private → same unit); base classes from `dep/`. Tags: `via base
  (virtual?)`, `vai para o override de X`, `receptor não resolvido` (`with`, function result,
  unknown type) → read by hand
- Textual (no compiler): say in the coverage note that the map was used and what it left unresolved

Large or unfamiliar branch: sweep it with an `Explore` agent or `delphi-navigator` and read the
interesting files yourself — you own the judgment, the agent only finds where to look.

## 2. Same bar as `review-mine`

Read `~/.claude/references/delphi-conventions.md`, and look for the same things `review-mine` looks
for: bugs, initialization, memory, exceptions, **implementation quality** (performance, design —
`review-mine` §4 "Implementation"), headers, conventions. A diff that does what the ticket asks but
is built poorly (O(n²) where a dictionary fits, query inside a loop, reimplements an existing helper)
is a 🟠 to fix, not taste. Run the **design pass** (`review-mine` §4) on the whole MR before the
first line comment. Same severity ladder
(🔴/🟠/🟡/❓). The **verification discipline is stricter here**, not looser — a wrong comment on
someone else's MR costs them a round trip and costs you credibility. Read the whole method, trace
the caller (`delphi-callflow`), and if you can't confirm it, phrase it as a question rather than an
assertion. A reviewer asking "esse fluxo pode entrar com a lista vazia?" is useful; a reviewer
asserting a bug that isn't there is not.

### External contract — when it applies

Same step as `review-mine` §2b (partner spec before judging what the MR sends/accepts); divergence from the spec → 🟠 comment citing the spec line.

### Conventions pass — mandatory, every run

Every review goes through the conventions validation before the report goes out — never left for
the user to ask for afterwards. Its findings go in the same report, in file order with the rest.

1. **Alignment** — from the repo root:
   `python ~/.claude/skills/review-mine/scripts/check_align.py <merge-base>`
   Each hit on a line the MR added/changed is a 🟡; a hit on an untouched or merely renamed line
   whose misalignment already existed in the target is left out.
   Then `python ~/.claude/skills/review-mine/scripts/check_branches.py <merge-base>` — if/else if
   chain hiding its decision (same term in 3+ conditions, `TryGetValue` in a condition whose
   variable a later branch uses). Each hit → 🟡 with the reshaped chain (success case first, §6;
   lookup computed before the chain); empty output covers only those two shapes, the design pass still reads the rest
2. **Headers** — `delphi-header-review report --commit <sha> --tag <ROT-XXXXX>` for **each**
   commit of the branch. Confirm the report actually listed the changed methods (it only sees
   `TClass.Method`; free functions → check by hand and say so). New methods need
   `Criacao ... [TAG]`.
3. **Section by section** — walk `delphi-conventions.md` §1–§19 over the added/changed lines only:
   naming/prefixes, declaration order/alignment, `const` on String, `uses`, `begin/end`,
   log format (`Label: value; `), `try..except`/`Result` default, record `Init`, collections
   (`ContainsKey` + `[]` → `TryGetValue`).
4. **Count before you flag a form rule** — `grep -c` the pattern vs. its alternative in the repo
   (`source/`) before writing the comment. The codebase majority beats the reference file; when they
   disagree, drop the comment and tell the user the reference needs fixing.
5. **Pre-existing** — before flagging, `git show <merge-base>:<file>` + grep: if the same line/pattern
   was already in the target, it's not this MR's finding.

### Test evidence pass — mandatory, every run

The MR's test evidence (description section, attached log/image) must prove what the diff changes.
Judge content, not form — the author's layout won't match `runtime-test` §8; the bar is
`runtime-test` §1/§4: one scenario per new decision path, each with a log that proves it.

1. **Paths** — from the diff, list every changed *observable behavior*: each new branch/guard
   (both sides), each counting/side-effect point, each call site of the new code (same counter
   incremented in SOD and RT = two paths), plus each item the ticket asked for
2. **Map** — each path → the scenario that exercises it. Path with no scenario = hole3. **Each scenario**
   - Log message exists in the code (`grep` the literal) and is written **only** by that path;
     a line two paths write (e.g. a `finally` catch-all) proves neither
   - Claimed result (counter value, field, state) shown in the evidence (instrumentation read,
     log with the value, screenshot), not only asserted in the text; image not accessible
     → say it wasn't seen
   - Log lines out of order or missing the setup → note, not a comment
4. **No evidence at all** for a change in behavior → 🟠 `Faltou a evidência dos testes`
5. **Hole** → 🟡 one comment listing the missing scenarios (`Faltou testar o ajuste no RT e ...`);
   🟠 when the hole is the ticket's main ask
6. Report → table path × scenario × ✅/🟡/❌ in the coverage note, before the verdict

### Independent adversary — only when asked

Runs only when the user asks for it (`adversário`, `segunda opinião`) — not on every review. The
quick second opinion lives in bode ("segunda opinião" in the task's changes tab). When asked, launch
it **before** forming a verdict, in parallel with your own reading — it must not inherit your
conclusion or the author's framing.

- `Agent`, `subagent_type: general-purpose`; the prompt carries only:
  - worktree path, `<merge-base>..<sha>`, the ticket's requirement (Jira "O que precisa ser feito")
  - the task: "assume the change is wrong; find the input/state that breaks it or contradicts the
    ticket, and every condition side that never runs in some caller (down to the input validation
    that decides whether the case exists); each claim with `arquivo:linha`; unproven → NÃO PROVADO"
  - never: the MR description, the author's explanation, other reviews (NeloDuo, colleagues), your hypotheses
- Each finding it returns → prove or refute in the code (`arquivo:linha`) and list it in the
  report, section **Revisor independente**: finding × ✅ procede / ❌ refutado × prova
  - ❌ refutado = the claim is false in the code (the access, the path, the state does not exist);
    "harmless", "sem risco real", "atomic", "same pattern elsewhere" are not refutations — the
    fact stands, so it goes through §3 and the conventions like any finding of mine
  - The agent's own downgrade ("BAIXA", "sem risco real") is its opinion, not a verdict: check the
    fact against `delphi-conventions.md` before taking the severity
- A finding you can't settle → stays open; it blocks the verdict (below)

### Condition matrix — mandatory, every run

Every condition the diff adds, or keeps on a changed path (`if`/`else`, `case`, loop guard,
early `Exit`), × every caller of the changed method:

| Condição (arquivo:linha) | Chamador | Lado | Roda quando | Prova (arquivo:linha) |
|---|---|---|---|---|

- "Roda quando" = the concrete input/state, traced down to where it is created or validated;
  never an assumption ("GTD vencida foi criada antes")
- Cell without proof → `NÃO PROVADO`
- Side that never runs in a caller → finding (dead branch / condition that decides nothing there)
- Side that runs only in an edge case → name the edge; it is the test the evidence must cover
- Goes in the report before the verdict, and in the re-review (§4b) over the current diff

### Reference parity — when the ticket, a thread or the user names a reference (FIXGateway, other service)

Read the reference's code before judging the MR, and compare side by side:

| Evento (leitura, resposta, timer vence, logon, disconnect, envio) | Referência faz (arquivo:linha) | MR faz (arquivo:linha) |
|---|---|---|

- Cover every event that touches the state the MR adds, not only the one in the ticket; disconnect/logon
  = where the state is cleared (reference clears in disconnect → MR clears there too, not where it "happens to work")
- Names of the fields/methods that play the same role → same names as the reference (`m_HeartBeatSendTimer`/`m_HeartBeatRcvdTimer`)
- Every divergence → 🟠 comment or question to the user; never justify it myself (ticket literal, "the
  counterpart violates the protocol") and never leave it as "fica como está"
- Code I suggest in a comment → same table before posting; my snippet can introduce the divergence

### Conventions agent — mandatory, last step of every run

After the matrix, my own passes and the adversary (if it ran), before the verdict: launch the
`check-convencoes` agent (`subagent_type: check-convencoes`) with the worktree, `<merge-base>..<sha>`,
the tag and the list of findings already in the report. Each violation it returns → a comment in
the report (§4) unless already raised; its "Perguntas" → ❓ or settled in the code; its
"Divergências da referência" → told to the user. Its findings follow the adversary rule: dropped
only when the fact is false in the code. Re-review → run it again over the MR as it is now.

### Verdict gate

- Verdict only with every matrix cell proven and every adversary finding settled (when it ran); otherwise
  `Parecer: ⏸ PENDENTE — falta provar <célula/achado>` and stop
- Changing a verdict already given → only with a new fact proven in the code, named in the reply;
  another reviewer's comment, the user's question or a bot approval → rerun the matrix (and the
  adversary, if it ran)
  for that point, never flip on the claim itself

## 3. What is worth a comment

| Comment | Don't comment |
|---|---|
| Bug, leak, double free, uninitialized read | Untouched code that the MR didn't change |
| Correct but poor implementation (slow, reinvented, convoluted) — with the concrete alternative | Performance nitpick off the hot path with no real gain |
| Missing/wrong `try..except` or log | Something another reviewer already raised |
| Convention violation in **new** code | Taste with no rule and no measurable gain ("eu faria diferente") |
| Missing `Modificado` on a changed method | The same nitpick repeated 8× — one comment naming the pattern |
| Diff contradicts the ticket or the MR description | Something the ticket explicitly asked for |
| Part of the ticket left unimplemented | Scope the ticket left open and the author closed reasonably |
| Something you genuinely can't follow → question | Praise-only notes padding the count |

Author's local pattern beats the global rule when it's consistent and deliberate. If a file does
something its own way throughout, a comment on one instance of it is noise.

## 4. Output — pastable

Grouped by file, in file order (the reviewer reads the diff top to bottom), each comment in its own
block so it can be copied without editing. Comment text in **pt-BR**, in the team's voice: short,
direct, imperative, no preamble. Proper accentuation (`cabeçalho`, `não`, `descrição`, `conexão`) —
never strip accents, in the report or in the review `.md` (the JSON and the `.md` are UTF-8). Code
identifiers and quoted source text stay exactly as in the code.

```
MR !412 — Fix trailing stop gain (Vinicius Martins)
feature/trailing-stop → develop   |   4 comentários sugeridos, 1 já coberto
https://gitlab.nelogica.com.br/...

── source/Order/TrailingU.pas:214  🔴
> m_lstPending é lida aqui mas só é criada no AddOrder. O timer chama ProcessOrder
> antes disso (OrderCtrlU.pas:88), dá AV na primeira execução. Cria no constructor?

── source/Order/TrailingU.pas:388  🟡
> Result sem valor default antes do try — se der exceção no meio, volta indefinido.

── source/Order/TrailingU.pas:401  ❓
> Esse ProcessOrder pode entrar com a lista vazia? Se puder, o StopGain fica com o
> valor do ciclo anterior.

── source/Order/OrderCtrlU.pas:52  🟠
> Falta o Modificado [ROT-86167] no header — o corpo do método mudou.

Já coberto: TrailingU.pas:77 (extrair classe) — Matheus já comentou nesse thread.
```

- **Voice — how the user writes a comment** (target length: one sentence, two at most)
  - State the problem or the action, nothing else: `a lista está sendo criada duas vezes.`,
    `Isso aqui faz a hash ser criada sempre.`, `Faltou add o modificado`,
    `Vale criar um RemoveUnusedSyncHubConnectionAgents para o sinacor tbm`
  - Informal, 1st person welcome (`Eu particularmente gosto de...`, `tbm`, `pra`)
  - No mechanism walkthrough, no "como no X faz Y", no list of every other occurrence, no
    suggested replacement text — the author reads the anchored line; add the why only when the
    defect isn't visible from it (one clause)
  - Code snippet only when the expected form isn't obvious from one sentence
- The `>` lines are the comment verbatim — nothing in them that the user has to rewrite before
  pasting. No `file:line` inside the text, the anchor is the heading.
- Severity marker in the heading is for the user's triage, not part of the comment.
- Findings you couldn't confirm go in as ❓ questions, or don't go in.
- **Verdict — last thing in the reply, every run** (first review and re-review), after the `.md`
  path of §5:
  ```
  Parecer: ✅ APROVAR — <one line why>
  Parecer: ❌ PEDIR AJUSTES — <the 🔴/🟠 that block, by file:line>
  ```
  - Any 🔴/🟠 left → PEDIR AJUSTES; only 🟡/❓ → APROVAR, naming the ones worth a reply
- Before the verdict, a **Passe de design** block — never omitted, it is the proof the pass ran:
  my sketch from the ticket (3–5 lines, written before reading the author's code) × what the
  diff did; then every new/changed routine and every changed `if`/`else if` chain, one line each
  (`ok` or the finding it became). A chain read only for "does each side run" (condition matrix)
  is not a design read
- Before the verdict, the coverage note: what was read (files/commits, the ticket, the existing threads), the
  conventions pass (`check_align` hits kept/dropped, header report result), and anything skipped
  and why. A branch where nothing is worth commenting is a valid, one-paragraph
  answer — say it's clean and why.
- The heading uses the MR `title` and `author` from the lookup; name the ticket key when a finding
  rests on what the ticket asked for, so the author can check the same source.

## 4b. Re-review — the author pushed fixes

Same conversation as the previous review, or the user gives the previously reviewed commit. Still
no code changes.

- **What changed** → `git log <prev>..HEAD` + `git diff <prev>..HEAD`
  - Author amended/force-pushed (`<prev>` not an ancestor of `HEAD`: `git merge-base --is-ancestor`
    fails) → `git range-diff <merge-base>..<prev> <merge-base>..HEAD`; fall back to the whole MR
    diff against the merge base
- **Each previous comment** (the review `.md` of the last round, or this conversation) → ✅
  resolvido / 🟡 parcial / ❌ não resolvido, with `file:line` in the new code and one line on why
- **Design pass again** over the whole MR as it is now (`review-mine` §4), not only over the
  previous comments: a design problem the earlier round missed is still a finding, and line
  comments it absorbs get replaced by it
- **New code of the fixes** → same bar as §2 and the conventions pass, over the lines changed
  since `<prev>` only; nothing already raised in an earlier round
- **Condition matrix again** (§2) over the MR as it is now, plus the adversary if the user asked for
  it; verdict gate applies
- **Test evidence pass again** (§2) over the current MR description — the author may have added
  or changed tests in the round
- **Output**
  1. Previous comments with their status
  2. New findings in the §4 pastable format, `round` = next round (`R2`, `R3`…)
  3. Verdict (§4) → APROVAR or PEDIR AJUSTES
- `.md` (§5) → a **new file per round** (`review-<iid>-R<n>.md`, `export`); never append to or edit
  the previous round's `.md` — it is the record of what that round sent and dropped
  - Only the new findings and the unresolved ones worth repeating; never resend a comment already
    marked `[enviado]`
  - An unsent comment of an earlier round I still want sent → copy it into the new `.md` with the
    new round tag, keeping the user's `[ ]` if they unchecked it; the old block stays untouched

## 5. Posting as drafts — always create the `.md` after the report

After the report, **always** write the comments to a review `.md` — don't ask — and **do not open it**:
put the `.md` as an `nvim-open:` link (`[review-<iid>-R<n>.md](nvim-open:<abs path with />)`, never a bare path) right before the verdict (§4); the user opens it when they want. The `.md` is the single source; the user then finishes in whichever of the two ways
they prefer, and both are valid. Neither ever publishes: comments become **draft notes** (pending
review), and the user clicks Submit review on GitLab. Token: `GITLAB_PAT_WRITE` (read from
`HKCU\Environment`, so no terminal restart after saving it).

**1. Create the `.md`** — write the comments to a JSON (`[{path, line, sev, round, text}]`, text in
pt-BR as above), export (no `nvim-open`):

```bash
python ~/.claude/skills/review-theirs/scripts/review_drafts.py export --comments <json> --repo <worktree> \
  --mr <iid> --base <merge-base> --out <md>
```

One `## [x] <sev> <round> | <abs path>:<line>` block per comment: the user edits the text, flips
`[x]`/`[ ]`, `gF` on the path opens the code, and `<leader>grd` on the block opens the **MR diff**
(diffview, `<merge-base>..HEAD`, file selected, cursor on the line — nvim module `lua/review.lua`).
`--base` is what lets `<leader>grd` know the range; without it the module falls back to the
merge base with `upstream/develop`.

- `export` only once, to create the `.md`; `--repo` = absolute worktree path (relative resolves against the cwd)
- Afterwards (add, change, merge, drop a comment) → Edit only that block in the `.md`; never re-export (it rewrites the file and wipes the user's edits and `[x]`/`[ ]`)

**2a. Finish in nvim** — on "aprova", `post` (`--dry-run` first to show what goes):

```bash
python ~/.claude/skills/review-theirs/scripts/review_drafts.py post --md <md> --repo <worktree> \
  --base <merge-base> --project Roteamento/<repo> --mr <iid> [--dry-run]
```

**2b. Finish in the HTML page** — when the user asks for it, serve the **same `.md`** (run in the
background, give the URL): each block becomes a card with its code excerpt, editable text, checkbox
(`[x]`/`[ ]` from the `.md`), an nvim button and a GitLab link; **Aprovar comentarios** creates the
drafts. Edits autosave to `<md>.edits.json` — they are **not** written back into the `.md` text.

```bash
python ~/.claude/skills/review-theirs/scripts/review_page.py --comments <md> --repo <worktree> \
  --base <merge-base> --project Roteamento/<repo> --mr <iid> --port 8765
```

Both paths:
- Only what is in the `.md` gets posted — every comment of the report goes in it, including the
  ones with no line (MR description, scope). Never create a draft by a side API call: it skips the
  user's edit/uncheck and the `[enviado]` marker
  - Comment with no line → JSON item without `path`/`line`; export writes `## [x] <sev> <round> | geral`
- Each comment anchors on a line inside a diff hunk (changed or context): a line outside every hunk
  (e.g. the method signature when only the body far below changed) turns into a general comment →
  anchor on the changed line of that method
- Each draft goes on its line; when GitLab rejects the position (line collapsed in the diff) it
  becomes a general draft that starts with `path:line`.
- A created draft rewrites its block's marker to `[enviado <linha|geral> #id]` in the `.md` — so
  neither path resends what the other created, and a rerun never duplicates.
- `post` refuses when the local HEAD is not the MR head; the page shows a warning.
- Restarting the server invalidates an open tab (new CSRF token) — tell the user to press F5; the
  page now says so instead of failing silently.
- After the user says it's done, confirm via the API: `draft_notes` (pending) and the MR `notes`
  (published) — use curl/Python, not PowerShell `Invoke-RestMethod` (5.1 wraps a JSON array as one
  item and miscounts).
