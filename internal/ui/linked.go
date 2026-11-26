package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/session"
)

// linkedSessions devolve os workspaces ativos ligados ao MR/issue: pelo MR
// (ref ou issue do MR, mesma regra do contexto do Claude) ou pela issue.
func (m Model) linkedSessions(it *focusItem) []session.Session {
	if m.sess == nil {
		return nil
	}
	var out []session.Session
	for _, s := range m.sess.Sessions {
		if !s.Active() {
			continue
		}
		if it.mr != nil && hub.FindMR(s, []gitlab.MR{*it.mr}) != nil ||
			it.issue != nil && s.IssueKey() == it.issue.Key {
			out = append(out, s)
		}
	}
	return out
}

// wsBadge marca na linha do MR/issue os workspaces já ligados a ele — verde
// se está aberto no herdr, apagado se fechado (a reabre).
func (m Model) wsBadge(it *focusItem) string {
	var parts []string
	for _, s := range m.linkedSessions(it) {
		if s.Workspace != "" {
			parts = append(parts, okStyle.Render("ws "+s.Name()))
		} else {
			parts = append(parts, dim.Render("ws "+s.Name()+" (fechado)"))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return dim.Render(" · ") + strings.Join(parts, dim.Render(", "))
}

// itemRow monta a linha selecionável de um MR/issue com o selo do workspace.
func (m Model) itemRow(text string, it *focusItem) row {
	return row{text: text + m.wsBadge(it), item: it}
}

// openLinked põe em foco no herdr o workspace ligado ao item, reabrindo-o se
// estiver fechado.
func (m Model) openLinked(it *focusItem) (tea.Model, tea.Cmd) {
	linked := m.linkedSessions(it)
	if len(linked) == 0 {
		m.sui.info = dim.Render("nenhum workspace para o item — c cria")
		return m, nil
	}
	s := linked[0]
	if s.Workspace != "" {
		return m, m.focusCmd(s.Workspace, s.Name())
	}
	m.sui.info = dim.Render("abrindo " + s.Name() + "…")
	return m, m.reopenCmd(s)
}
