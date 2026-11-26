package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/notas"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/worktree"
)

// wsDay é o quanto uma tarefa andou hoje: commits na branch e anotações.
type wsDay struct {
	name    string
	title   string
	commits []string
	notes   []string
}

type wsDayMsg struct{ days []wsDay }

// loadWSDay junta, fora da UI (git é lento), o dia de cada workspace ativo
// ou concluído hoje.
func (m Model) loadWSDay() tea.Cmd {
	if m.sess == nil {
		return nil
	}
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var list []session.Session
	for _, s := range m.sess.Sessions {
		if s.Active() || s.Finished != nil && !s.Finished.Before(dayStart) {
			list = append(list, s)
		}
	}
	dataDir := m.sess.Dir()
	return func() tea.Msg {
		var days []wsDay
		for _, s := range list {
			d := wsDay{name: s.Name(), title: s.Title, notes: notas.OfDay(dataDir, notas.Key(s), now)}
			if s.Kind != session.KindFree {
				d.commits = worktree.CommitsSince(hub.Dir(s), dayStart)
			}
			if len(d.commits) > 0 || len(d.notes) > 0 {
				days = append(days, d)
			}
		}
		return wsDayMsg{days: days}
	}
}

func (m Model) writeWSDay(b *strings.Builder) {
	b.WriteString("\n" + section.Render("🧩 O que cada tarefa andou hoje") + "\n")
	if m.sui.wsDay == nil {
		b.WriteString(dim.Render("  carregando…") + "\n")
		return
	}
	if len(m.sui.wsDay) == 0 {
		b.WriteString(dim.Render("  nenhum commit nem anotação hoje") + "\n")
		return
	}
	width := max(36, m.width-12) // largura útil do viewport, sem a margem
	for _, d := range m.sui.wsDay {
		title := d.title
		if title == d.name {
			title = ""
		}
		b.WriteString("  " + warnStyle.Render(d.name) + " " + title + "\n")
		for _, c := range d.commits {
			b.WriteString("    " + dim.Render("● ") + truncate(c, width-6) + "\n")
		}
		for _, n := range d.notes {
			for i, l := range wrapWords(n, width-6) {
				mark := "  "
				if i == 0 {
					mark = dim.Render("✎ ")
				}
				b.WriteString("    " + mark + l + "\n")
			}
		}
	}
}

// wrapWords quebra o texto em linhas de até n colunas, nas palavras.
func wrapWords(s string, n int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		switch {
		case line == "":
			line = w
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(w) <= n:
			line += " " + w
		default:
			out = append(out, line)
			line = w
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}
