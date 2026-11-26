package ui

import (
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/timmers/wmonit/internal/claude"
	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/session"

	"charm.land/lipgloss/v2"
)

// linkOpt é um destino do o: a issue do Jira ou um MR.
type linkOpt struct {
	label string
	url   string
}

// sessionLinks lista a issue e o MR ligados ao workspace, nessa ordem.
func (m Model) sessionLinks(s session.Session) []linkOpt {
	var out []linkOpt
	if k := s.IssueKey(); k != "" {
		label := warnStyle.Render(k) + " Jira"
		if m.fetch.ji != nil {
			for _, is := range m.fetch.ji.Open {
				if is.Key == k {
					label += " " + dim.Render(truncate(is.Summary, 70))
				}
			}
		}
		out = append(out, linkOpt{label: label, url: m.jiraURL(k)})
	}
	mr, ref := m.sessionMR(s)
	if mr == nil && m.fetch.gl != nil {
		mr = hub.FindMR(s, m.fetch.gl.Merged)
	}
	url := ""
	switch {
	case mr != nil:
		url = mr.WebURL
	case m.live.mrStatus[ref] != nil:
		url = m.live.mrStatus[ref].WebURL
	}
	if ref != "" && url != "" {
		label := okStyle.Render(ref) + " MR"
		if mr != nil {
			label += " " + dim.Render(truncate(mr.ShortTitle(), 70))
		}
		out = append(out, linkOpt{label: label, url: url})
	}
	if len(out) == 0 && s.URL != "" {
		out = append(out, linkOpt{label: s.URL, url: s.URL})
	}
	return out
}

// itemLinks lista o item das abas GitLab/Jira e o que está ligado a ele: a
// issue do MR, ou os MRs da issue.
func (m Model) itemLinks(it *focusItem) []linkOpt {
	if it.mr != nil {
		out := []linkOpt{{label: okStyle.Render(it.mr.ShortRef()) + " MR " + dim.Render(truncate(it.mr.ShortTitle(), 70)), url: it.mr.WebURL}}
		if k := it.mr.JiraKey(); k != "" {
			out = append(out, linkOpt{label: warnStyle.Render(k) + " Jira", url: m.jiraURL(k)})
		}
		return out
	}
	out := []linkOpt{{label: warnStyle.Render(it.issue.Key) + " Jira " + dim.Render(truncate(it.issue.Summary, 70)), url: m.itemURL(it)}}
	if m.fetch.gl != nil {
		seen := map[string]bool{}
		for _, list := range [][]gitlab.MR{m.fetch.gl.OpenMRs, m.fetch.gl.Merged} {
			for _, mr := range list {
				if ref := mr.ShortRef(); mr.JiraKey() == it.issue.Key && !seen[ref] {
					seen[ref] = true
					out = append(out, linkOpt{label: okStyle.Render(ref) + " MR " + dim.Render(truncate(mr.ShortTitle(), 70)), url: mr.WebURL})
				}
			}
		}
	}
	return out
}

// openLinks abre direto quando há um destino só; com mais de um, pergunta.
func (m Model) openLinks(name string, links []linkOpt) (tea.Model, tea.Cmd) {
	switch len(links) {
	case 0:
		return m, nil
	case 1:
		return m, openURLCmd(links[0].url)
	}
	var labels, plain, values []string
	for _, l := range links {
		labels = append(labels, l.label)
		plain = append(plain, l.url)
		values = append(values, l.url)
	}
	m.sui.pick = pickState{purpose: pickURL, title: "🌐 Abrir no navegador — " + name, labels: labels, plain: plain, values: values, back: m.mode}
	m.mode = modePicking
	return m, nil
}

// popup diz se a escolha abre numa janela centralizada sobre a tela, como a
// ajuda; a do L é uma lista longa com filtro e ocupa a tela toda.
func (pk pickState) popup() bool { return pk.purpose != pickLink }

func (m Model) pickPopup() string {
	pk := m.sui.pick
	var b strings.Builder
	b.WriteString(helpTitle.Render(pk.title) + "\n\n")
	for i, l := range pk.labels {
		cursor := "  "
		if i == pk.cursor {
			cursor = cursorStyle.Render("▌ ")
		}
		b.WriteString(cursor + l + "\n")
	}
	b.WriteString("\n" + dim.Render("j/k move · enter escolhe · esc cancela"))
	w := min(max(40, lipgloss.Width(b.String())+4), max(40, m.width-6))
	return helpBox.Width(w).Render(b.String())
}

type menuItem struct {
	action string
	label  string
}

// Ações dos menus da aba Workspaces.
const (
	actMessage   = "message"
	actInterrupt = "interrupt"
	actTrust     = "trust"
	actDiff      = "diff"
	actShip      = "ship"
	actSleep     = "sleep"
	actRemove    = "remove"
	actArchive   = "archive"
	actDiscard   = "discard"
	actClean     = "clean"
	actPrompt    = "prompt:" // + o texto mandado ao Claude
)

// openMenu mostra as ações para escolher com j/k e enter; com uma só, executa
// direto — perguntar não acrescenta nada.
func (m Model) openMenu(r wsRow, title string, items []menuItem) (tea.Model, tea.Cmd) {
	switch len(items) {
	case 0:
		return m, nil
	case 1:
		return m.runAction(r, items[0].action)
	}
	var labels, plain, values []string
	for _, it := range items {
		labels = append(labels, it.label)
		plain = append(plain, it.label)
		values = append(values, it.action)
	}
	m.sui.pick = pickState{purpose: pickAction, title: title, labels: labels, plain: plain, values: values, target: rowKey(r), back: m.mode}
	m.mode = modePicking
	return m, nil
}

// rowKey identifica a linha do menu: um refresh com ele aberto pode
// reordenar a lista, e a ação não pode cair em outro workspace.
func rowKey(r wsRow) string {
	switch r.kind {
	case rowHub:
		return "hub"
	case rowOther:
		return "other:" + r.other.Label
	}
	return "sess:" + r.sess.ID
}

func (m Model) rowByKey(key string) (wsRow, bool) {
	for _, r := range m.wsRows() {
		if rowKey(r) == key {
			return r, true
		}
	}
	return wsRow{}, false
}

func (m Model) claudeMenu(r wsRow) (tea.Model, tea.Cmd) {
	if r.kind == rowSession && !r.sess.Active() {
		return m, nil
	}
	var items []menuItem
	a, hasAgent := m.rowAgent(r)
	if hasAgent {
		if _, asks := m.sui.trust[a.Name]; asks {
			items = append(items, menuItem{actTrust, "Confirma a pasta 🔐"})
		}
	}
	items = append(items, menuItem{actMessage, "Manda mensagem ao Claude"})
	if r.kind == rowSession && r.sess.Workspace != "" {
		items = append(items, m.skillItems(r.sess)...)
	}
	if hasAgent {
		items = append(items, menuItem{actInterrupt, "Interrompe o Claude"})
	}
	return m.openMenu(r, "🤖 Claude — "+m.rowName(r), items)
}

// skillAction é um pedido pronto que usa uma skill do usuário: o menu do
// Claude o oferece e o wmonit_send o manda pelo id (nome da skill sem a /).
type skillAction struct {
	ID, Label, Text string
}

// skillItems são os pedidos prontos no menu do Claude.
func (m Model) skillItems(s session.Session) []menuItem {
	var out []menuItem
	for _, a := range m.skillActions(s) {
		out = append(out, menuItem{actPrompt + a.Text, a.Label + dim.Render("  /"+a.ID)})
	}
	return out
}

// skillActionIDs são os ids das ações que cabem no workspace.
func (m Model) skillActionIDs(s session.Session) []string {
	var ids []string
	for _, a := range m.skillActions(s) {
		ids = append(ids, a.ID)
	}
	return ids
}

// skillActions são os pedidos prontos que fazem sentido para o workspace.
// /runtime-test só no trabalho próprio: o prompt inicial proíbe build por
// conta própria, então o pedido é explícito.
func (m Model) skillActions(s session.Session) []skillAction {
	skill := func(name, label, text string) skillAction {
		return skillAction{strings.TrimPrefix(name, "/"), label, text}
	}
	var out []skillAction
	if s.IsReview() {
		if s.MRRef() != "" {
			out = append(out, skill("/review-theirs", "Revisa o MR de novo",
				claude.ReReviewPrompt(s.ReviewedSHA)))
		}
	} else if s.Mode == session.ModeTicket {
		out = append(out, skill("/ticket-analysis", "Cria o .md da análise",
			"Rode a skill /ticket-analysis na fase 3: crie o .md da análise deste chamado no formato da skill, com o que já levantamos nesta conversa."))
	} else {
		_, ref := m.sessionMR(s)
		if st := m.live.mrStatus[ref]; ref != "" && (s.Mode == session.ModeApplyReview || (st != nil && !st.BlockingDiscussionsResolved)) {
			out = append(out, skill("/mr-comments-apply", "Aplica os comentários do MR",
				"Rode a skill /mr-comments-apply. NÃO commite: o commit da tarefa já existe e o amend é meu — deixe as alterações sem commit. NÃO faça push e NÃO responda nem resolva threads no GitLab."))
		}
		out = append(out, skill("/review-mine", "Revisa meu trabalho",
			"Rode a skill /review-mine sobre a branch inteira (commits desde a branch base). É só relatório: não altere código."))
		if isDelphi(hub.Dir(s)) {
			out = append(out, skill("/delphi-header-review", "Revisa os cabeçalhos dos métodos",
				"Rode a skill /delphi-header-review sobre os commits desta branch."))
		}
		out = append(out, skill("/static-test", "Valida sem rodar",
			"Rode a skill /static-test sobre o último commit."))
		out = append(out, skill("/runtime-test", "Valida rodando",
			"Rode a skill /runtime-test sobre o último commit. Este pedido é a autorização para buildar e executar."))
	}
	if k := s.IssueKey(); k != "" {
		out = append(out, skill("/jira-task", "Relê a tarefa no Jira",
			"Rode a skill /jira-task na issue "+k+" e me diga o que há de novo em relação ao que você já sabia."))
	}
	return out
}

// isDelphi diz se o worktree é de um projeto Delphi (há um .dproj até dois
// níveis abaixo da raiz).
func isDelphi(dir string) bool {
	for _, pat := range []string{"*.dproj", "*/*.dproj", "*/*/*.dproj"} {
		if found, _ := filepath.Glob(filepath.Join(dir, pat)); len(found) > 0 {
			return true
		}
	}
	return false
}

func (m Model) shipMenu(r wsRow) (tea.Model, tea.Cmd) {
	if r.kind != rowSession || !r.sess.Active() {
		return m, nil
	}
	return m.openMenu(r, "🚚 Entrega — "+r.sess.Name(), []menuItem{
		{actDiff, "Mostra o diff"},
		{actShip, "Entrega a tarefa"},
	})
}

func (m Model) removeMenu(r wsRow) (tea.Model, tea.Cmd) {
	var items []menuItem
	if r.kind == rowSession {
		if r.sess.Active() && r.sess.Workspace != "" {
			items = append(items, menuItem{actSleep, "Adormece workspace"})
		}
		if r.sess.Active() {
			items = append(items, menuItem{actArchive, "Arquiva workspace" + dim.Render("  apaga o worktree e guarda a conversa")})
		}
		items = append(items, menuItem{actRemove, "Remove workspace"})
		if r.sess.Active() {
			items = append(items, menuItem{actDiscard, "Remove workspace descartando mudanças"})
		}
	}
	if stale := m.staleItems(); len(stale) > 0 {
		var names []string
		for _, it := range stale {
			names = append(names, it.Session.Name())
		}
		items = append(items, menuItem{actClean, "Limpa os " + strconv.Itoa(len(stale)) + " finalizados: " + strings.Join(names, ", ")})
	}
	if len(items) == 0 {
		return m, nil
	}
	// O cancelar garante a pergunta mesmo com uma opção só: remover nunca
	// executa direto.
	title := "💤 Adormecer, arquivar ou remover"
	if r.kind == rowSession {
		title += " — " + r.sess.Name()
	}
	return m.openMenu(r, title, append(items, menuItem{"", dim.Render("Cancela")}))
}

func (m Model) runAction(r wsRow, action string) (tea.Model, tea.Cmd) {
	switch action {
	case actMessage:
		m.sui.target = m.rowTarget(r)
		return m.describe()
	case actInterrupt:
		if a, ok := m.rowAgent(r); ok {
			return m, m.interruptCmd(a.Name)
		}
	case actTrust:
		if a, ok := m.rowAgent(r); ok {
			if keys, asks := m.sui.trust[a.Name]; asks {
				delete(m.sui.trust, a.Name)
				return m, m.confirmTrustCmd(a.Name, keys)
			}
		}
	case actDiff:
		return m.openDiff(r.sess)
	case actShip:
		m.sui.info = dim.Render("entregando " + r.sess.Name() + " (push, MR, Jira)…")
		return m, m.shipCmd(r.sess)
	case actSleep:
		return m, m.sleepCmd(r.sess)
	case actArchive:
		m.sui.info = dim.Render("arquivando " + r.sess.Name() + "…")
		return m, m.archiveCmd(r.sess)
	case actRemove, actDiscard:
		return m, m.removeCmd(r.sess, action == actDiscard)
	case actClean:
		return m.cleanStale()
	}
	if text, ok := strings.CutPrefix(action, actPrompt); ok {
		return m, m.sendPromptCmd(m.rowTarget(r), text)
	}
	return m, nil
}

// sleepCmd fecha o workspace no herdr e mantém a sessão, o worktree e a
// conversa: o a reabre e retoma de onde parou.
func (m Model) sleepCmd(s session.Session) tea.Cmd {
	h := m.hr
	return func() tea.Msg {
		if ws, ok := hub.Poll(h).WorkspaceByLabel(s.Label); ok {
			if err := h.CloseWorkspace(ws.ID); err != nil {
				return sessActionMsg{id: s.ID, err: err}
			}
		}
		return sessActionMsg{id: s.ID, info: dim.Render(s.Name() + " adormecido — a retoma a conversa")}
	}
}
