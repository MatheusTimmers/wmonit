// Hoje: a agenda do dia montada do que o wmonit já sabe (`wmonit today
// --json`), sem depender de você cadastrar nada: lembretes (inclusive os que
// se repetem, como "toda terça"), seus MRs pedindo você, reviews esperando (a mais velha primeiro) e issues de prioridade
// alta. Seções recolhem com clique; o item abre no navegador; o círculo
// conclui o lembrete; o + adiciona (sintaxe do wmonit: @today 15:00,
// @toda-terça 16:00, !alta).

import { View, div, svg } from "gpui-kit";
import { v_flex, h_flex, InputState, Input, Scrollbar } from "gpui-base";
import { exec, home, layout, theme, watchFolder } from "herdr";

const DEBOUNCE = 5000;
const FALLBACK = 60000;
const dataDir = () => `${home().replace(/\\/g, "/")}/.local/share/wmonit`;
const pad = (n) => String(n).padStart(2, "0");
const isoDay = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
// Com a sidebar recolhida (trilho < 160 px, como o spaces) desenha só uma
// célula por seção: a contagem na cor da seção, a lista no tooltip.
function find(node, id) {
  if (node?.id === id) return node;
  for (const child of node?.children ?? []) {
    const found = find(child, id);
    if (found) return found;
  }
  return null;
}
const narrow = () => (find(layout(), "sidebar")?.size?.px ?? Infinity) < 160;
const HIGH = /^(highest|high|alta|crítica|critica|critical|blocker)$/i;

// Quando vence o lembrete: atrasado, hora de hoje, amanhã ou a data.
function when(task, now) {
  const today = isoDay(now);
  const tomorrow = isoDay(new Date(now.getTime() + 86400000));
  const hm = `${pad(now.getHours())}:${pad(now.getMinutes())}`;
  if (!task.due) return { label: "", late: false, order: "9" };
  const late = task.due < today || (task.due === today && task.due_time && task.due_time <= hm);
  const order = `${task.due} ${task.due_time ?? "99:99"}`;
  if (late) return { label: task.due === today ? `${task.due_time} atrasado` : "atrasado", late, order };
  if (task.due === today) return { label: task.due_time ? `hoje ${task.due_time}` : "hoje", late, order };
  if (task.due === tomorrow) return { label: `amanhã${task.due_time ? " " + task.due_time : ""}`, late, order };
  return { label: `${task.due.slice(8, 10)}/${task.due.slice(5, 7)}${task.due_time ? " " + task.due_time : ""}`, late, order };
}

function age(iso) {
  if (!iso) return "";
  const h = (Date.now() - Date.parse(iso)) / 3600000;
  return h < 1 ? "agora" : h < 24 ? `há ${Math.round(h)} h` : `há ${Math.round(h / 24)} d`;
}

// Prioridade alta ou maior: selo e fundo na cor da prioridade (o lembrete
// dessas repete o alerta até ser concluído).
const PRIO = { critical: { label: "crítica", tone: "ansi1" }, high: { label: "alta", tone: "ansi3" } };
const tint = (c, a) => (/^#[0-9a-f]{6}$/i.test(c ?? "") ? c + a : null);

const REPEAT = { dom: "todo domingo", seg: "toda segunda", ter: "toda terça", qua: "toda quarta", qui: "toda quinta", sex: "toda sexta", "sáb": "todo sábado" };

export default class Today extends View {
  init(_props, cx) {
    this.data = null;
    this.error = null;
    this.busy = false;
    this.dirty = false;
    this.last = 0;
    this.adding = false;
    this.doing = null;
    this.hover = null;
    this.note = null;
    this.folded = new Set(JSON.parse(localStorage.getItem("folded") ?? "[]"));
    this.input = InputState.new({ placeholder: "lembrete · @today 15:00 · @toda-terça 16:00" });
    this.input.on("submit", (_e, cx) => this.add(cx));
    this.load(cx);
    cx.timer.every(1000, (cx) => {
      const now = Date.now();
      if ((this.dirty && now - this.last >= DEBOUNCE) || now - this.last >= FALLBACK) this.load(cx);
    });
    cx.spawn(async (cx) => {
      for (;;) {
        try {
          await watchFolder(dataDir());
        } catch {
          return;
        }
        this.dirty = true;
      }
    });
  }

  load(cx) {
    if (this.busy) return;
    this.busy = true;
    this.dirty = false;
    this.last = Date.now();
    cx.spawn(async (cx) => {
      try {
        const r = await exec("wmonit", ["today", "--json"], { timeout: 20000 });
        if (r.code !== 0) throw new Error((r.stderr || r.stdout).trim());
        this.data = JSON.parse(r.stdout);
        this.error = null;
      } catch (e) {
        this.error = String(e?.message ?? e);
      }
      this.busy = false;
      cx.notify();
    });
  }

  run(args, cx, after) {
    cx.spawn(async (cx) => {
      const r = await exec("wmonit", args, { timeout: 20000 }).catch((e) => ({ code: 1, stderr: String(e) }));
      this.note = r.code === 0 ? null : (r.stderr || r.stdout).trim();
      if (r.code === 0 && after) after();
      this.doing = null;
      this.last = 0;
      cx.notify();
    });
  }

  add(cx) {
    const text = this.input.value().trim();
    if (!text) return;
    this.run(["tasks", "add", text], cx, () => { this.input.set_value(""); this.adding = false; });
  }

  browse(url) {
    if (url) exec("rundll32", ["url.dll,FileProtocolHandler", url]);
  }

  // As seções do dia, na ordem de urgência. Cada item: { key, title, meta,
  // tone, url?, task? }.
  sections(t, now) {
    const d = this.data ?? {};
    const seen = new Set();
    const once = (url) => (url && seen.has(url) ? false : (url && seen.add(url), true));
    const out = [];
    // Alerta ativo (alta ou mais, já vencido) primeiro; o resto pelo vencimento.
    const rank = (x) => (PRIO[x.priority] && when(x, now).late ? "0" : "1") + when(x, now).order;
    const tasks = [...(d.tasks ?? [])].sort((a, b) => rank(a).localeCompare(rank(b)));
    out.push({ id: "tasks", label: "Lembretes", tone: t.dim, add: true, items: tasks.map((x) => {
      const w = when(x, now);
      return { key: `task-${x.text}-${x.due}`, title: x.text, meta: [w.label, REPEAT[x.repeat] ? `↻ ${REPEAT[x.repeat]}` : ""].filter(Boolean).join(" · "),
        prio: PRIO[x.priority] ? { label: PRIO[x.priority].label, tone: t[PRIO[x.priority].tone] } : null, late: w.late, task: x };
    }) });
    const mine = d.my_open_mrs ?? [];
    const needs = mine.filter((m) => m.status && m.status !== "pronto para merge" && once(m.url));
    out.push({ id: "needs", label: "Seus MRs pedem você", tone: t.ansi3, items: needs.map((m) => ({ key: `needs-${m.ref}`, title: m.title, meta: `${m.ref} · ${m.status}`, tone: t.ansi3, url: m.url })) });
    const reviews = [...(d.review_pending ?? [])].sort((a, b) => Date.parse(a.updated) - Date.parse(b.updated)).filter((m) => once(m.url));
    out.push({ id: "reviews", label: "Reviews esperando", tone: t.ansi4, items: reviews.map((m) => ({ key: `rev-${m.ref}`, title: m.title, meta: [m.ref, age(m.updated)].filter(Boolean).join(" · "), tone: t.ansi4, url: m.url })) });
    const high = (d.in_progress ?? []).filter((i) => HIGH.test(i.priority ?? "") && once(i.url));
    out.push({ id: "high", label: "Prioridade alta", tone: t.ansi1, items: high.map((i) => ({ key: `hi-${i.key}`, title: i.summary, meta: `${i.key} · ${i.status}`, tone: t.ansi1, url: i.url })) });
    return out.filter((s) => s.items.length || s.add);
  }

  row(it, t) {
    const hovered = this.hover === it.key;
    const doing = this.doing === it.key;
    const lead = it.task
      ? div().id(`done-${it.key}`).size(14).flex_none().rounded(7).border_1().cursor_pointer()
        .border_color(hovered || doing ? t.ansi2 : it.prio ? it.prio.tone : it.late ? t.ansi1 : t.dim).when(doing, (el) => el.bg(t.ansi2))
        .tooltip(it.task.repeat ? "concluir esta e agendar a próxima" : "concluir")
        .on_click((_e, cx) => { cx.stop_propagation(); this.doing = it.key; cx.notify(); this.run(["tasks", "done", it.task.text], cx); })
        .child(hovered && !doing ? div().size_full().flex().items_center().justify_center().text_size(9).text_color(t.ansi2).child("✓") : div())
      : div().size(7).flex_none().mx(3).rounded(4).bg(it.tone ?? t.dim);
    return h_flex().id(`it-${it.key}`).px(8).py(5).gap(9).items_center().rounded(7).flex_none()
      .when(Boolean(it.prio) && !hovered, (el) => el.bg(tint(it.prio.tone, "18") ?? t.raised))
      .when(hovered, (el) => el.bg(t.hover))
      .when(Boolean(it.url), (el) => el.cursor_pointer().on_click(() => this.browse(it.url)))
      .on_hover((h, cx) => {
        if (h) this.hover = it.key;
        else if (this.hover === it.key) this.hover = null;
        cx.notify();
      })
      .child(lead)
      .child(v_flex().flex_1().min_w(0).gap(1)
        .child(div().truncate().text_size(12.5).text_color(doing ? t.dim : t.foreground).child(it.title))
        .when(Boolean(it.meta || it.prio), (el) => el.child(h_flex().gap(5).items_center().min_w(0)
          .when(Boolean(it.prio), (row) => row.child(div().flex_none().px(5).rounded(6).text_size(9.5).font_semibold()
            .text_color(it.prio.tone).bg(tint(it.prio.tone, "2a") ?? t.raised).child(it.prio.label)))
          .child(div().truncate().text_size(10.5).text_color(it.late ? t.ansi1 : t.dim).child(it.meta ?? "")))));
  }

  section(s, t) {
    const folded = this.folded.has(s.id);
    const head = h_flex().id(`sec-${s.id}`).h(26).px(8).gap(6).items_center().flex_none().rounded(6).cursor_pointer()
      .text_size(10.5).text_color(t.dim).hover((x) => x.bg(t.hover))
      .on_click((_e, cx) => {
        folded ? this.folded.delete(s.id) : this.folded.add(s.id);
        localStorage.setItem("folded", JSON.stringify([...this.folded]));
        cx.notify();
      })
      .child(svg(`mods/workspace-chrome/chevron-${folded ? "right" : "down"}.svg`).size(10).flex_none())
      .child(div().font_semibold().child(s.label.toUpperCase()))
      .child(div().child(String(s.items.length)))
      .child(div().flex_1())
      .when(Boolean(s.add), (el) => el.child(div().id("today-add").size(20).flex().items_center().justify_center().rounded(5)
        .hover((x) => x.bg(t.raised).text_color(t.foreground)).tooltip("novo lembrete")
        .on_click((_e, cx) => { cx.stop_propagation(); this.adding = !this.adding; if (folded) this.folded.delete(s.id); cx.notify(); })
        .child(svg("mods/workspace-chrome/plus.svg").size(12))));
    const body = folded ? [] : [
      ...(s.add && this.adding ? [div().mx(8).my(4).h(30).px(8).flex().flex_none().items_center().rounded(7).border_1().border_color(t.accent).bg(t.background)
        .child(Input.new(this.input).h_full().text_size(12).text_color(t.foreground))] : []),
      ...s.items.map((it) => this.row(it, t)),
      ...(s.add && !s.items.length && !this.adding ? [div().px(30).pb(4).text_size(11.5).text_color(t.dim).child("nenhum lembrete")] : []),
    ];
    return v_flex().flex_none().gap(1).child(head).children(body);
  }

  rail(secs, late, t) {
    const cell = (id, tip, el) => h_flex().flex_none().justify_center().child(div().id(id).w(32).h(26).rounded(6)
      .flex().items_center().justify_center().hover((x) => x.bg(t.hover)).tooltip(tip).child(el));
    const tip = (s) => [s.label, ...s.items.slice(0, 8).map((it) => `· ${it.title}`), ...(s.items.length > 8 ? [`… +${s.items.length - 8}`] : [])].join("\n");
    return v_flex().size_full().min_h(0).bg(t.chrome).pt(4).gap(2).text_size(11.5)
      .child(cell("rail-today", late ? `Hoje · ${late} atrasado${late > 1 ? "s" : ""}` : "Hoje",
        svg("mods/workspace-chrome/clock.svg").size(14).text_color(late ? t.ansi1 : t.dim)))
      .children(secs.filter((s) => s.items.length).map((s) => {
        const red = s.id === "tasks" && late > 0;
        return cell(`rail-${s.id}`, tip(s), h_flex().gap(4).items_center()
          .child(div().size(6).rounded(3).bg(red ? t.ansi1 : s.tone))
          .child(div().text_color(red ? t.ansi1 : t.muted).child(String(s.items.length))));
      }));
  }

  render() {
    const t = theme();
    const now = new Date();
    const secs = this.sections(t, now);
    const late = secs[0]?.items.filter((x) => x.late).length ?? 0;
    if (narrow()) return this.rail(secs, late, t);
    return v_flex().size_full().min_h(0).bg(t.chrome).text_size(13)
      .child(h_flex().h(31).pl(16).pr(10).flex_none().gap(6).items_center().text_size(11.5).text_color(t.dim)
        .child("Hoje")
        .when(late > 0, (el) => el.child(div().px(6).rounded(8).text_size(10).text_color(t.ansi1).bg(/^#[0-9a-f]{6}$/i.test(t.ansi1) ? t.ansi1 + "22" : t.raised)
          .child(`${late} atrasado${late > 1 ? "s" : ""}`)))
        .child(div().flex_1())
        .when(this.busy, (el) => el.child(div().text_size(10).child("…"))))
      .child(div().flex_1().min_h(0).relative()
        .child(v_flex().id("today-list").absolute().inset_0().overflow_y_scroll().px(6).pb(10).gap(4)
          .children(secs.map((s) => this.section(s, t)))
          .when(Boolean(this.error && !this.data), (el) => el.child(div().px(10).text_size(11.5).text_color(t.ansi1).child(this.error))))
        .child(Scrollbar.vertical("today-list").absolute().inset_0()))
      .when(Boolean(this.note), (el) => el.child(div().px(16).py(6).text_size(11).text_color(t.ansi1).child(this.note)));
  }
}
