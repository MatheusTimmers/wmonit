package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/timmers/wmonit/internal/atencao"
	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/hoje"
	"github.com/timmers/wmonit/internal/jira"
)

func (m Model) atencaoDir() string { return atencao.Dir(m.sess.Dir()) }

func attentionLine(e atencao.Entry) string {
	icon, style := "💬", dim
	switch e.Kind {
	case atencao.KindPedido:
		icon, style = "🙋", warnStyle
	case atencao.KindMR:
		icon, style = "🔀", warnStyle
	case atencao.KindJira:
		icon, style = "🔗", warnStyle
	}
	return style.Render(icon+" "+truncate(e.Text, 140)) + dim.Render(" · "+e.At.Format("15:04"))
}

// flagMR deixa a mudança do MR no workspace de cada tarefa ligada a ele.
func (m *Model) flagMR(ref, text string) {
	if m.sess == nil {
		return
	}
	for _, s := range m.sess.Sessions {
		if !s.Active() {
			continue
		}
		_, r := m.sessionMR(s)
		if s.MRRef() != "" {
			r = s.MRRef()
		}
		if r == ref {
			_ = atencao.Put(m.atencaoDir(), atencao.Entry{Session: s.ID, Kind: atencao.KindMR, Text: ref + ": " + text, At: time.Now()})
		}
	}
}

// flagIssue deixa a mudança da issue no workspace de cada tarefa dela.
func (m *Model) flagIssue(key, text string) {
	if m.sess == nil {
		return
	}
	for _, s := range m.sess.Sessions {
		if s.Active() && strings.EqualFold(s.IssueKey(), key) {
			_ = atencao.Put(m.atencaoDir(), atencao.Entry{Session: s.ID, Kind: atencao.KindJira, Text: text, At: time.Now()})
		}
	}
}

// saveToday grava o retrato do GitLab e do Jira para o `wmonit today`.
func (m Model) saveToday() {
	if m.sess == nil || m.fetch.gl == nil && m.fetch.ji == nil {
		return
	}
	snap := hoje.Snapshot{At: m.fetch.updated}
	mr := func(x gitlab.MR) hoje.MR {
		out := hoje.MR{Ref: x.ShortRef(), Title: x.ShortTitle(), URL: x.WebURL, Jira: x.JiraKey(), Updated: x.UpdatedAt}
		if st := m.live.mrStatus[out.Ref]; st != nil {
			if p := st.Problems(); len(p) > 0 {
				out.Status = strings.Join(p, " · ")
			} else if st.Ready() {
				out.Status = "pronto para merge"
			}
		}
		return out
	}
	if gl := m.fetch.gl; gl != nil {
		for _, x := range gl.ReviewPending {
			snap.ReviewPending = append(snap.ReviewPending, mr(x))
		}
		for _, x := range gl.OpenMRs {
			snap.MyOpenMRs = append(snap.MyOpenMRs, mr(x))
		}
	}
	if ji := m.fetch.ji; ji != nil {
		open := append([]jira.Issue{}, ji.Open...)
		sort.SliceStable(open, func(i, j int) bool { return open[i].PrioRank < open[j].PrioRank })
		base := strings.TrimRight(m.cfg.Jira.URL, "/")
		for _, is := range open {
			x := hoje.Issue{Key: is.Key, Summary: is.Summary, Status: is.Status, Priority: is.Priority, Due: is.Due}
			if base != "" {
				x.URL = base + "/browse/" + is.Key
			}
			if is.Category == "indeterminate" {
				snap.InProgress = append(snap.InProgress, x)
			} else {
				snap.OtherIssues = append(snap.OtherIssues, x)
			}
		}
	}
	_ = hoje.Save(m.sess.Dir(), snap)
}
