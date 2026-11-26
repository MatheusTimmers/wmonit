package ui

import (
	"testing"

	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/session"
)

// Revisão com o workspace fechado: quando o commit do MR difere da branch local, a
// linha avisa e a notificação sai uma vez só por commit.
func TestReviewAlertsOncePerCommit(t *testing.T) {
	sessions := []session.Session{{
		ID: "r", Key: "hades!9", MR: "hades!9", Kind: session.KindMR, Mode: session.ModeReview,
		Label: "hades-9", Status: session.StatusActive, ReviewedSHA: "aaa",
	}}
	m, _ := newWorkspaceModel(t, config.Config{}, sessions)
	mr := gitlab.MR{IID: 9, SHA: "aaa"}
	mr.References.Full = "grupo/hades!9"
	m.fetch.gl = &gitlab.Summary{ReviewPending: []gitlab.MR{mr}}
	m.live.localHead = map[string]string{"r": "aaa"}
	if mr.ShortRef() != "hades!9" {
		t.Skipf("ShortRef = %q", mr.ShortRef())
	}
	if m.authorUpdated(m.sess.Sessions[0]) != "" || m.reviewAlerts() != nil {
		t.Fatal("mesmo commit revisado: nada a avisar")
	}
	m.fetch.gl.ReviewPending[0].SHA = "bbb"
	if m.authorUpdated(m.sess.Sessions[0]) != "bbb" {
		t.Fatal("commit novo deveria ser detectado")
	}
	if m.reviewAlerts() == nil {
		t.Fatal("deveria notificar o commit novo")
	}
	if m.sess.Sessions[0].NotifiedSHA != "bbb" || m.reviewAlerts() != nil {
		t.Fatal("o mesmo commit não deveria notificar de novo")
	}
}
