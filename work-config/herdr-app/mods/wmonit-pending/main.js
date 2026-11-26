// O que ainda não tem workspace no wmonit: reviews pedidas a você, seus MRs
// abertos e as issues atribuídas, do retrato que o wmonit grava a cada
// atualização (`wmonit ws pending --json`; issues só nos status que pedem
// código, [jira] code_statuses), issues agrupadas por status. Filtro por tipo no topo; no hover
// de cada item, "Criar" abre a criação do workspace no wmonit (preenchida) e
// ↗ abre no navegador.

import { View, div, svg } from "gpui-kit";
import { v_flex, h_flex, Scrollbar } from "gpui-base";
import { exec, home, theme, watchFolder, settings } from "herdr";

const KINDS = [
  { id: "all", label: "Tudo" },
  { id: "review", label: "Reviews", icon: "git-compare", what: "review" },
  { id: "mr", label: "MRs", icon: "git-branch", what: "MR" },
  { id: "issue", label: "Issues", icon: "file-text", what: "issue" },
];
// A pasta de dados muda muito (sessões, pedidos, logs): relê no máximo a
// cada 5 s; o timer de 1 min cobre o que o watch perder.
const DEBOUNCE = 5000;
const FALLBACK = 60000;

const dataDir = () => `${home().replace(/\\/g, "/")}/.local/share/wmonit`;
const kindOf = (id) => KINDS.find((k) => k.id === id);

function since(at) {
  if (!at) return "";
  const min = Math.round((Date.now() - Date.parse(at)) / 60000);
  return min < 1 ? "agora" : min < 60 ? `há ${min} min` : `há ${Math.round(min / 60)} h`;
}

// Cor do status do Jira/MR pela palavra: entregue, em andamento, esperando
// alguém, ou neutro.
function statusColor(t, status) {
  const s = (status ?? "").toLowerCase();
  if (/deploy|termin|conclu|merge|pronto|done/.test(s)) return t.ansi2;
  if (/aplicando|andamento|desenvolv|progress|execu/.test(s)) return t.ansi4;
  if (/esperando|revis|review|aguard|bloque|pend|falh/.test(s)) return t.ansi3;
  return t.muted;
}

// Fundo translúcido de uma cor #rrggbb.
const tint = (c, alpha) => (/^#[0-9a-f]{6}$/i.test(c ?? "") ? c + alpha : undefined);

export default class Pending extends View {
  init(_props, cx) {
    this.items = [];
    this.at = null;
    this.error = null;
    this.busy = false;
    this.dirty = false;
    this.last = 0;
    this.note = null;
    this.hover = null;
    this.creating = null;
    this.filter = localStorage.getItem("filter") ?? "all";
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
          return; // sem watch, fica o timer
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
    cx.notify();
    cx.spawn(async (cx) => {
      try {
        const r = await exec("wmonit", ["ws", "pending", "--json"], { timeout: 30000 });
        if (r.code !== 0) throw new Error((r.stderr || r.stdout || `saiu com ${r.code}`).trim());
        const d = JSON.parse(r.stdout);
        this.items = d.items ?? [];
        this.at = d.at;
        this.error = null;
      } catch (e) {
        this.error = String(e?.message ?? e);
      }
      this.busy = false;
      cx.notify();
    });
  }

  create(it, cx) {
    this.creating = it.ref;
    this.note = null;
    cx.notify();
    cx.spawn(async (cx) => {
      try {
        const r = await exec("wmonit", ["ws", "open", it.url], { timeout: 60000 });
        this.note = { ok: r.code === 0, text: (r.code === 0 ? r.stdout : r.stderr || r.stdout).trim() || (r.code === 0 ? "criação aberta no wmonit" : "falhou") };
      } catch (e) {
        this.note = { ok: false, text: String(e?.message ?? e) };
      }
      this.creating = null;
      cx.notify();
    });
  }

  browse(it) {
    exec("rundll32", ["url.dll,FileProtocolHandler", it.url]);
  }

  chip(k, count, t) {
    const on = this.filter === k.id;
    return h_flex().id(`pf-${k.id}`).h(24).px(9).gap(6).flex_none().items_center().rounded(12).cursor_pointer()
      .text_size(11.5).border_1().border_color(on ? t.accent : t.border)
      .bg(on ? tint(t.accent, "26") ?? t.selected : t.background)
      .text_color(on ? t.foreground : t.muted).hover((s) => s.bg(t.hover).text_color(t.foreground))
      .on_click((_e, cx) => {
        this.filter = k.id;
        localStorage.setItem("filter", k.id);
        cx.notify();
      })
      .child(k.label)
      .child(div().text_size(10.5).text_color(on ? t.accent : t.dim).child(String(count)));
  }

  action(id, icon, label, t, onClick) {
    return h_flex().id(id).h(24).px(8).gap(5).flex_none().items_center().rounded(6).cursor_pointer()
      .text_size(11.5).text_color(t.muted).bg(t.raised).border_1().border_color(t.border)
      .hover((s) => s.text_color(t.foreground).border_color(t.accent))
      .on_click((_e, cx) => { cx.stop_propagation(); onClick(cx); })
      .when(Boolean(icon), (el) => el.child(svg(`mods/workspace-chrome/${icon}.svg`).size(12)))
      .child(label);
  }

  row(it, t, mono) {
    const k = kindOf(it.kind);
    const key = `${it.kind}-${it.ref}`;
    const hovered = this.hover === key;
    const busy = this.creating === it.ref;
    const sc = statusColor(t, it.status);
    return h_flex().id(`p-${key}`).px(10).py(8).gap(10).items_center().rounded(8).flex_none()
      .when(hovered, (el) => el.bg(t.hover))
      .on_hover((h, cx) => {
        if (h) this.hover = key;
        else if (this.hover === key) this.hover = null;
        cx.notify();
      })
      .on_click((_e, cx) => this.create(it, cx))
      .tooltip(`${it.title}\n${it.ref}${it.jira ? ` · ${it.jira}` : ""} — clique para criar o workspace`)
      .child(h_flex().size(28).flex_none().items_center().justify_center().rounded(7)
        .bg(tint(t.accent, "1f") ?? t.raised)
        .child(svg(`mods/workspace-chrome/${k?.icon ?? "file-text"}.svg`).size(14).text_color(t.accent)))
      .child(v_flex().flex_1().min_w(0).gap(3)
        .child(div().truncate().text_size(13).text_color(t.foreground).child(it.title))
        .child(h_flex().gap(6).items_center().min_w(0).text_size(11).text_color(t.dim)
          .child(div().flex_none().font_family(mono).child(it.ref))
          .when(Boolean(it.jira), (el) => el.child(div().flex_none().child("·")).child(div().flex_none().font_family(mono).child(it.jira)))))
      .child(hovered || busy
        ? h_flex().gap(4).flex_none()
          .child(this.action(`pc-${key}`, "plus", busy ? "abrindo…" : "Criar", t, (cx) => this.create(it, cx)))
          .child(this.action(`po-${key}`, null, "↗", t, () => this.browse(it)))
        : it.status && it.kind !== "issue"
          ? div().flex_none().max_w(130).truncate().px(7).py(2).rounded(10).text_size(10.5)
            .text_color(sc).bg(tint(sc, "22") ?? t.raised).child(it.status)
          : div().flex_none());
  }

  render() {
    const t = theme();
    const mono = settings().font_family ?? "JetBrains Mono";
    const count = (id) => (id === "all" ? this.items.length : this.items.filter((it) => it.kind === id).length);
    const shown = this.filter === "all" ? this.items : this.items.filter((it) => it.kind === this.filter);
    // Seções: reviews e MRs pelo tipo; issues pelo status, na ordem em que o
    // wmonit manda (a de [jira] code_statuses).
    const sections = [];
    for (const k of KINDS.slice(1)) {
      const list = shown.filter((it) => it.kind === k.id);
      if (!list.length) continue;
      if (k.id !== "issue") {
        sections.push({ label: k.label.toUpperCase(), color: null, list });
        continue;
      }
      const byStatus = new Map();
      for (const it of list) {
        const s = it.status || "Sem status";
        if (!byStatus.has(s)) byStatus.set(s, []);
        byStatus.get(s).push(it);
      }
      for (const [s, items] of byStatus) sections.push({ label: s, color: statusColor(t, s), list: items });
    }
    const rows = [];
    for (const sec of sections) {
      rows.push(h_flex().px(10).pt(rows.length ? 12 : 4).pb(4).gap(7).items_center().text_size(10.5).text_color(t.dim)
        .when(Boolean(sec.color), (el) => el.child(div().size(7).flex_none().rounded(4).bg(sec.color)))
        .child(div().flex_none().font_semibold().text_color(sec.color ? t.muted : t.dim).child(sec.label))
        .child(div().flex_none().child(String(sec.list.length)))
        .child(div().flex_1().h(1).bg(t.border)));
      rows.push(...sec.list.map((it) => this.row(it, t, mono)));
    }
    const empty = this.error
      ? div().text_color(t.ansi1).child(this.error)
      : div().text_color(t.dim).child(this.busy && !this.items.length ? "Carregando…" : this.items.length ? "Nada neste filtro" : "Tudo o que está aberto já tem workspace ✓");
    return v_flex().id("wmonit-pending").size_full().min_h(0).rounded(10).overflow_hidden().bg(t.background).border_1().border_color(t.border)
      .text_color(t.foreground).text_size(13)
      .child(v_flex().flex_none().px(14).pt(12).pb(10).gap(10).border_b(1).border_color(t.border)
        .child(h_flex().gap(8).items_center()
          .child(div().font_semibold().child("Sem workspace"))
          .child(div().flex_1())
          .child(div().text_size(11).text_color(t.dim).child(this.busy ? "atualizando…" : since(this.at)))
          .child(h_flex().id("pending-refresh").size(24).items_center().justify_center().rounded(6).cursor_pointer().text_color(t.dim)
            .hover((s) => s.bg(t.hover).text_color(t.foreground)).tooltip("atualizar")
            .on_click((_e, cx) => this.load(cx))
            .child(div().text_size(14).child("⟳"))))
        .child(h_flex().gap(6).flex_wrap().children(KINDS.map((k) => this.chip(k, count(k.id), t)))))
      .child(div().flex_1().min_h(0).relative()
        .child(v_flex().id("pending-list").absolute().inset_0().overflow_y_scroll().px(6).py(6).gap(1)
          .children(rows)
          .when(!rows.length, (el) => el.child(div().p(12).text_size(12.5).child(empty))))
        .child(Scrollbar.vertical("pending-list").absolute().inset_0()))
      .when(Boolean(this.error && this.items.length), (el) => el.child(div().px(14).py(6).text_size(11).text_color(t.ansi1).child(this.error)))
      .when(Boolean(this.note), (el) => el.child(h_flex().px(14).py(8).gap(8).items_center().border_t(1).border_color(t.border)
        .text_size(11.5).text_color(this.note.ok ? t.muted : t.ansi1)
        .child(div().flex_1().min_w(0).child(this.note.text))
        .child(div().id("pending-note-x").cursor_pointer().text_color(t.dim).hover((s) => s.text_color(t.foreground))
          .on_click((_e, cx) => { this.note = null; cx.notify(); }).child(svg("mods/workspace-chrome/x.svg").size(11)))));
  }
}
