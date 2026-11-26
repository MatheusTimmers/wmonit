package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/timmers/wmonit/internal/session"
)

// authorUpdated devolve o commit do MR quando ele difere do HEAD da branch
// local de uma revisão com o workspace fechado (o autor subiu ajustes); vazio
// se não. Com o workspace aberto você já está nele.
func (m Model) authorUpdated(s session.Session) string {
	if !s.Active() || !s.IsReview() || s.ReviewedSHA == "" || s.Workspace != "" || m.fetch.gl == nil {
		return ""
	}
	local := m.live.localHead[s.ID]
	if local == "" {
		return ""
	}
	ref := s.MRRef()
	for _, mr := range m.fetch.gl.ReviewPending {
		if mr.ShortRef() == ref && mr.SHA != "" && mr.SHA != local {
			return mr.SHA
		}
	}
	return ""
}

// reviewAlerts avisa uma vez por commit quando o autor sobe ajustes num MR
// cuja revisão está com o workspace fechado.
func (m *Model) reviewAlerts() tea.Cmd {
	var bodies []string
	changed := false
	for _, s := range m.sess.Sessions {
		sha := m.authorUpdated(s)
		if sha == "" || sha == s.NotifiedSHA {
			continue
		}
		m.sess.Update(s.ID, func(x *session.Session) { x.NotifiedSHA = sha })
		changed = true
		bodies = append(bodies, "o autor subiu ajustes em "+s.MRRef()+" — a reabre e re-revisa")
	}
	if changed {
		m.save(m.sess.Save())
	}
	return notifyAll("wmonit — review", bodies)
}

// focusSession põe o cursor na linha da sessão id.
func (m *Model) focusSession(id string) {
	for i, r := range m.wsRows() {
		if r.kind == rowSession && r.sess.ID == id {
			m.cursor = i
			return
		}
	}
}
