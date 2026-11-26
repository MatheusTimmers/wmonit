package plugin

import (
	"testing"
	"time"

	"github.com/timmers/wmonit/internal/atencao"
	"github.com/timmers/wmonit/internal/herdr"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/session"
)

func TestQueueOrder(t *testing.T) {
	now := time.Now()
	snap := hub.Snapshot{
		At: now,
		Workspaces: []herdr.Workspace{
			{ID: "w1", Label: "rot-1"}, {ID: "w2", Label: "rot-2"}, {ID: "w3", Label: "rot-3"}, {ID: "w4", Label: "solto"},
		},
		Agents: []herdr.Agent{
			{Name: "a1", WorkspaceID: "w1", Status: herdr.StatusDone},
			{Name: "a2", WorkspaceID: "w2", Status: herdr.StatusBlocked},
			{Name: "a3", WorkspaceID: "w3", Status: herdr.StatusIdle},
			{Name: "a4", WorkspaceID: "w4", Status: herdr.StatusWorking},
		},
	}
	sess := []session.Session{
		{ID: "s1", Workspace: "w1", Status: session.StatusActive},
		{ID: "s2", Workspace: "w2", Status: session.StatusActive},
		{ID: "s3", Workspace: "w3", Status: session.StatusActive},
	}
	entries := []atencao.Entry{
		{Session: "s1", Kind: atencao.KindFim, Text: "terminei", At: now.Add(-time.Minute)},
		{Session: "s2", Kind: atencao.KindPedido, Text: "posso rodar o git push?", At: now.Add(-time.Minute)},
		{Session: "s3", Kind: atencao.KindMR, Text: "rot!3: thread nova", At: now},
		// fim de vez já visto (agent idle) não entra sozinho
		{Session: "s3", Kind: atencao.KindFim, Text: "velho", At: now.Add(-time.Hour)},
	}
	q := Queue(snap, sess, entries)
	if len(q) != 3 {
		t.Fatalf("fila = %+v", q)
	}
	want := []struct {
		ws, text string
	}{{"w2", "posso rodar o git push?"}, {"w3", "rot!3: thread nova"}, {"w1", "terminei"}}
	for i, w := range want {
		if q[i].WorkspaceID != w.ws || q[i].Text != w.text {
			t.Errorf("fila[%d] = %+v, quer %s %q", i, q[i], w.ws, w.text)
		}
	}
}
