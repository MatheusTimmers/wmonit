// Ações do wmonit sobre a tarefa de um space (aberto pelo menu do botão
// direito no space, com props { space, action }): enviar (ship), adormecer,
// arquivar, remover e anotar. Tudo pelo `wmonit ws`, que acha a tarefa pelo
// nome do space. Ship, arquivar e remover pedem confirmação.

import { View, div } from "gpui-kit";
import { v_flex, h_flex, InputState, Input } from "gpui-base";
import { exec, props, closeOverlay, theme } from "herdr";

const CONFIRM_MS = 4000;
const ARMED_FROM_MENU_MS = 60000;
const ACTIONS = [
  { id: "ship", label: "Enviar (ship)", hint: "push da branch e cria/atualiza o MR", confirm: true },
  { id: "sleep", label: "Adormecer", hint: "fecha o space; a retoma depois", confirm: false },
  { id: "archive", label: "Arquivar", hint: "remove o worktree e guarda a conversa", confirm: true },
  { id: "remove", label: "Remover", hint: "fecha o space e apaga o worktree (a branch fica)", confirm: true },
];

export default class Actions extends View {
  init(_props, cx) {
    this.name = props()?.space ?? "";
    this.info = null;
    this.error = null;
    this.busy = null;
    this.armed = null;
    this.result = null;
    this.note = InputState.new({ placeholder: "anotar na tarefa (Enter)" });
    this.note.on("submit", (_e, cx) => this.addNote(cx));
    // Abre com o `ws list` (meio segundo); o `ws info` inspeciona o worktree
    // (segundos) e só completa commits/sem commit depois.
    cx.spawn(async (cx) => {
      try {
        const r = await this.wmonit(["ws", "list", "--json"], 20000);
        if (r.code !== 0) throw new Error((r.stderr || r.stdout).trim());
        const want = this.name.toLowerCase();
        this.info = (JSON.parse(r.stdout) ?? []).find((w) => (w.name ?? "").toLowerCase() === want || w.id === this.name) ?? null;
        if (!this.info) throw new Error(`${this.name} não está na lista do wmonit`);
        this.info.dirty = 0;
        this.counting = true;
        cx.spawn(async (cx) => {
          const r = await this.wmonit(["ws", "info", this.info.id, "--json"], 20000).catch(() => null);
          try { if (r?.code === 0) this.info = JSON.parse(r.stdout); } catch {}
          this.counting = false;
          cx.notify();
        });
      } catch (e) {
        this.error = String(e?.message ?? e);
      }
      // Ação escolhida no menu do space: adormecer roda já; as que pedem
      // confirmação abrem armadas (um clique confirma).
      const chosen = this.info && ACTIONS.find((a) => a.id === props()?.action);
      if (chosen?.confirm) this.armed = { id: chosen.id, until: Date.now() + ARMED_FROM_MENU_MS };
      else if (chosen) this.run(chosen, cx);
      cx.notify();
    });
  }

  wmonit(args, timeout) {
    return exec("wmonit", args, { timeout });
  }

  run(a, cx) {
    if (this.busy) return;
    if (a.confirm && this.armed?.id !== a.id) {
      this.armed = { id: a.id, until: Date.now() + CONFIRM_MS };
      cx.notify();
      return;
    }
    this.armed = null;
    this.busy = a.id;
    this.result = `${a.label}…`;
    cx.notify();
    cx.spawn(async (cx) => {
      try {
        const r = await this.wmonit(["ws", a.id, this.info?.id ?? this.name], 240000);
        this.result = (r.code === 0 ? r.stdout : r.stderr || r.stdout).trim() || (r.code === 0 ? "feito" : `falhou (${r.code})`);
      } catch (e) {
        this.result = String(e?.message ?? e);
      }
      this.busy = null;
      cx.notify();
    });
  }

  addNote(cx) {
    const text = this.note.value().trim();
    if (!text || this.busy) return;
    this.busy = "note";
    cx.notify();
    cx.spawn(async (cx) => {
      try {
        const r = await this.wmonit(["ws", "note", this.info?.id ?? this.name, "-m", text], 20000);
        this.result = (r.code === 0 ? r.stdout : r.stderr || r.stdout).trim() || "anotado";
        if (r.code === 0) this.note.set_value("");
      } catch (e) {
        this.result = String(e?.message ?? e);
      }
      this.busy = null;
      cx.notify();
    });
  }

  render(cx) {
    const t = theme();
    if (this.armed && Date.now() > this.armed.until) this.armed = null;
    const i = this.info;
    const head = v_flex().gap(2).px(12).pt(10).pb(8).border_b(1).border_color(t.border)
      .child(div().font_semibold().truncate().child(i ? i.name : this.name || "sem space"))
      .when(Boolean(i?.title), (el) => el.child(div().text_size(11.5).text_color(t.muted).truncate().child(i.title)))
      .when(Boolean(i), (el) => el.child(div().text_size(11).text_color(t.dim).truncate()
        .child([i.branch, i.mr, i.jira_status, i.mr_status, this.counting ? "conferindo o worktree…" : i.dirty ? `${i.dirty} sem commit` : ""].filter(Boolean).join(" · "))));
    if (!i) {
      return v_flex().size_full().text_size(13).text_color(t.foreground).child(head)
        .child(div().p(12).text_size(12).text_color(this.error ? t.ansi1 : t.dim)
          .child(this.error ? `esse space não é uma tarefa do wmonit: ${this.error}` : "carregando…"));
    }
    const button = (a) => {
      const armed = this.armed?.id === a.id, busy = this.busy === a.id;
      return v_flex().id(`wm-${a.id}`).px(10).py(6).rounded(7).cursor_pointer()
        .when(armed, (el) => el.bg(t.selected)).hover((s) => s.bg(t.hover))
        .on_click((_e, cx) => this.run(a, cx))
        .child(div().text_color(armed ? t.ansi3 : t.foreground).child(busy ? `${a.label}…` : armed ? `${a.label} — clique de novo para confirmar` : a.label))
        .child(div().text_size(11).text_color(t.dim).child(a.hint));
    };
    return v_flex().size_full().text_size(13).text_color(t.foreground)
      .child(head)
      .child(v_flex().p(6).gap(1).children(ACTIONS.map(button)))
      .child(div().mx(10).mb(8).h(30).px(8).flex().items_center().rounded(7).border_1().border_color(t.border)
        .on_mouse_down("left", (_e, cx) => cx.stop_propagation())
        .child(Input.new(this.note).h_full().text_size(12).text_color(t.foreground)))
      .when(Boolean(this.result), (el) => el.child(div().px(12).py(8).border_t(1).border_color(t.border)
        .text_size(11.5).text_color(t.muted).child(this.result)))
      .child(h_flex().px(12).pb(8).justify_end()
        .child(div().id("wm-close").text_size(11).text_color(t.dim).cursor_pointer().hover((s) => s.text_color(t.foreground))
          .on_click(() => closeOverlay(props()?.overlay)).child("fechar")));
  }
}
