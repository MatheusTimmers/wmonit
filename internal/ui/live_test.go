package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/timmers/wmonit/internal/claude"
	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/demo"
	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/herdr"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/session"
)

func TestMRStatusAndMetadata(t *testing.T) {
	sessions := []session.Session{{
		ID: "ROT-512-x", Key: "ROT-512", Issue: "ROT-512", Title: "histórico", Service: "backoffice",
		Kind: session.KindIssue, Label: "rot-512", Workspace: "w1", Agent: "rot-512", Status: session.StatusActive,
	}}
	m, h := newWorkspaceModel(t, config.Config{}, sessions)
	mm0, _ := m.Update(metaDoneMsg{})
	m = mm0.(Model)
	cmd := m.fetchMRStatus()
	if cmd == nil {
		t.Fatal("deveria buscar o status do MR da sessão")
	}
	mm, metaCmd := m.Update(cmd())
	m = mm.(Model)
	st := m.live.mrStatus["backoffice!412"]
	if st == nil || !st.HasConflicts {
		t.Fatalf("status = %+v", m.live.mrStatus)
	}
	if out := m.render(); !strings.Contains(out, "conflito com a branch de destino") {
		t.Fatalf("a linha deveria mostrar o conflito:\n%s", out)
	}
	if out := m.render(); strings.Contains(out, "CI") {
		t.Fatalf("o CI do GitLab não é usado e não aparece:\n%s", out)
	}
	if metaCmd == nil {
		t.Fatal("status novo deveria publicar metadata")
	}
	mm, _ = m.Update(metaCmd())
	m = mm.(Model)
	ws, _ := hub.Poll(h).Workspace("w1")
	if ws.Tokens["wm_task"] != "ROT-512" || ws.Tokens["wm_mr"] != "backoffice!412" || ws.Tokens["wm_ci"] != "" || !strings.Contains(ws.Tokens["wm_todo"], "conflito") {
		t.Fatalf("tokens = %v", ws.Tokens)
	}
	if m.publishMeta() != nil {
		t.Fatal("publicação deveria respeitar o intervalo")
	}
}

func TestShipKey(t *testing.T) {
	m, _ := newWorkspaceModel(t, config.Config{}, demoSessions())
	for i, r := range m.wsRows() {
		if r.kind == rowSession && r.sess.Key == "ROT-512" {
			m.cursor = i
		}
	}
	m, cmd := press(t, m, runes("s"))
	if cmd != nil || m.mode != modePicking || m.sui.pick.purpose != pickAction {
		t.Fatalf("s deveria abrir o menu de entrega: %+v", m.sui.pick)
	}
	m, _ = press(t, m, runes("j"))
	m, cmd = press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || m.mode != modeNormal || !strings.Contains(m.sui.info, "entregando") {
		t.Fatalf("entregar no menu deveria entregar: %q", m.sui.info)
	}
	msg := cmd()
	sm, ok := msg.(shippedMsg)
	if !ok || sm.err == nil {
		t.Fatalf("sem worktree real a entrega deveria falhar com erro: %#v", msg)
	}
	mm, _ := m.Update(sm)
	if out := mm.(Model).sui.info; !strings.Contains(out, "entrega:") {
		t.Fatalf("info = %q", out)
	}
}

func TestCleanStaleFromRemoveMenu(t *testing.T) {
	sessions := []session.Session{{
		ID: "ROT-498-x", Key: "ROT-498", Issue: "ROT-498", MR: "hades!9460", Service: "hades",
		Kind: session.KindIssue, Label: "rot-498", Status: session.StatusActive,
	}}
	m, _ := newWorkspaceModel(t, config.Config{}, sessions)
	if out := m.render(); !strings.Contains(out, "🧹 1 workspace") {
		t.Fatalf("deveria avisar do MR mergeado:\n%s", out)
	}
	for i, r := range m.wsRows() {
		if r.kind == rowSession {
			m.cursor = i
		}
	}
	m, cmd := press(t, m, runes("d"))
	if cmd != nil || m.mode != modePicking || !strings.Contains(m.render(), "rot-498") {
		t.Fatalf("d só abre o menu: %+v", m.sui.pick)
	}
	m, cmd = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd != nil || m.mode != modeNormal {
		t.Fatal("esc fecha o menu sem remover")
	}
	m, _ = press(t, m, runes("d"))
	m = selectAction(t, m, actClean)
	m, cmd = press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("limpar os finalizados deveria remover")
	}
}

func TestOpenAsksBetweenIssueAndMR(t *testing.T) {
	sessions := []session.Session{{
		ID: "ROT-498-x", Key: "ROT-498", Issue: "ROT-498", MR: "hades!9460", Service: "hades",
		Kind: session.KindIssue, Label: "rot-498", Status: session.StatusActive,
	}}
	m, _ := newWorkspaceModel(t, config.Config{Jira: config.Jira{URL: "https://jira"}}, sessions)
	for i, r := range m.wsRows() {
		if r.kind == rowSession {
			m.cursor = i
		}
	}
	m, cmd := press(t, m, runes("o"))
	if cmd != nil || m.mode != modePicking || m.sui.pick.purpose != pickURL || len(m.sui.pick.values) != 2 {
		t.Fatalf("o deveria perguntar entre issue e MR: %+v", m.sui.pick)
	}
	if v := m.sui.pick.values; v[0] != "https://jira/browse/ROT-498" || !strings.Contains(v[1], "9460") {
		t.Fatalf("destinos = %v", v)
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode != modeNormal {
		t.Fatal("esc volta")
	}
}

func TestOpenTarget(t *testing.T) {
	sources := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sources, "hades", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Claude: config.Claude{SourcesDir: sources}, Jira: config.Jira{URL: "https://jira"}}
	m, _ := newWorkspaceModel(t, cfg, nil)

	m = m.WithOpen("https://jira/browse/ROT-512")
	mm, _ := m.resolveOpen()
	m = mm.(Model)
	if m.mode != modeForm || m.sui.form.pending.sess.Key != "ROT-512" || m.open != "" {
		t.Fatalf("issue: mode=%v form=%+v", m.mode, m.sui.form)
	}

	m.mode, m.sui.form = modeNormal, nil
	m = m.WithOpen("hades!9470")
	mm, _ = m.resolveOpen()
	m = mm.(Model)
	if m.mode != modeForm || m.sui.form.pending.sess.MR != "hades!9470" || m.sui.form.pending.sess.Mode != session.ModeReview {
		t.Fatalf("mr: mode=%v form=%+v", m.mode, m.sui.form)
	}

	m.mode, m.sui.form = modeNormal, nil
	m = m.WithOpen("https://git/x/-/merge_requests/1")
	mm, _ = m.resolveOpen()
	if mm.(Model).mode != modeNormal || !strings.Contains(mm.(Model).sui.info, "não está entre") {
		t.Fatalf("mr desconhecido: %q", mm.(Model).sui.info)
	}
}

// O uso do Claude sai da lista (fica no detalhe): só o texto do detalhe o traz.
func TestUsageOnlyInDetail(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	id := claude.NewSessionID()
	proj := filepath.Join(cfgDir, "projects", "-x")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","timestamp":"2026-10-09T10:00:00Z","message":{"role":"user","content":"oi"}}
{"type":"assistant","timestamp":"2026-10-09T10:00:01Z","message":{"id":"a","model":"claude-opus-5-5","content":[],"usage":{"input_tokens":1000,"output_tokens":500}}}
`
	if err := os.WriteFile(filepath.Join(proj, id+".jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	sessions := []session.Session{{ID: "s1", Key: "ROT-512", Label: "rot-512", Workspace: "w1", Status: session.StatusActive, ClaudeSession: id}}
	cfg := config.Config{Claude: config.Claude{Prices: map[string]claude.Price{"opus": {Input: 5, Output: 25}}}}
	m, _ := newWorkspaceModel(t, cfg, sessions)
	m.live.usageAt, m.live.usageBusy = time.Time{}, false
	cmd := m.refreshUsage()
	if cmd == nil {
		t.Fatal("deveria ler o transcript")
	}
	mm, _ := m.Update(cmd())
	m = mm.(Model)
	if out := m.render(); strings.Contains(out, "pedido(s)") {
		t.Fatalf("uso do Claude voltou para a lista:\n%s", out)
	}
	u, ok := m.live.usage["s1"]
	if !ok || !strings.Contains(m.usageText(u.usage), "1 pedido(s) · 2k tokens · US$ 0.02") {
		t.Fatalf("uso não lido para o detalhe: %+v", u)
	}
}

var _ = demo.NewHerdr

// Agents sem nome (Claude aberto à mão no herdr) não podem dividir o status:
// um bloqueado entre ociosos notificava a cada leitura, sempre com o nome
// da primeira sessão de Agent vazio.
func TestUnnamedAgentsNotifyOnce(t *testing.T) {
	sessions := []session.Session{
		{ID: "a", Key: "ROT-1", Label: "rot-1", Workspace: "wA", Status: session.StatusActive},
		{ID: "b", Key: "ROT-2", Label: "rot-2", Workspace: "wB", Status: session.StatusActive},
	}
	m, _ := newWorkspaceModel(t, config.Config{}, sessions)
	snap := hub.Snapshot{
		At:         time.Now(),
		Workspaces: []herdr.Workspace{{ID: "wA", Label: "rot-1"}, {ID: "wB", Label: "rot-2"}},
		Agents: []herdr.Agent{
			{Kind: "claude", PaneID: "wA:p1", WorkspaceID: "wA", Status: herdr.StatusIdle},
			{Kind: "claude", PaneID: "wB:p1", WorkspaceID: "wB", Status: herdr.StatusIdle},
		},
	}
	m.applySnapshot(snap)
	snap.Agents[0].Status = herdr.StatusBlocked
	m.applySnapshot(snap)
	if got := m.agentOwner(snap.Agents[0]); got != "rot-1" {
		t.Fatalf("dono do agent sem nome = %q, esperado rot-1", got)
	}
	for i := 0; i < 3; i++ {
		if m.sui.lastStatus["pane:wA:p1"] != herdr.StatusBlocked || m.sui.lastStatus["pane:wB:p1"] != herdr.StatusIdle {
			t.Fatalf("status misturado: %v", m.sui.lastStatus)
		}
		old, seen := m.sui.lastStatus[snap.Agents[0].Key()]
		if !seen || old != herdr.StatusBlocked {
			t.Fatalf("leitura %d veria transição de novo (old=%q) → notificaria em loop", i, old)
		}
		m.applySnapshot(snap)
	}
}

type pathStatusSource struct {
	gitlabSource
	asked []string
}

func (p *pathStatusSource) MRStatus(ctx context.Context, projectID, iid int) (*gitlab.MRStatus, error) {
	return &gitlab.MRStatus{State: "opened"}, nil
}

func (p *pathStatusSource) MRStatusByPath(ctx context.Context, project string, iid int) (*gitlab.MRStatus, error) {
	p.asked = append(p.asked, fmt.Sprintf("%s!%d", project, iid))
	return &gitlab.MRStatus{State: "merged"}, nil
}

// MR de outra pessoa mergeado sai da fila de review: o status tem que ser
// lido pelo link da sessão, senão o "pronto para merge" antigo fica e o 🧹
// nunca aparece.
func TestMergedReviewIsRefreshedByURL(t *testing.T) {
	sessions := []session.Session{{
		ID: "r", Key: "backoffice!2368", MR: "backoffice!2368", Kind: session.KindMR, Mode: session.ModeReview,
		URL: "https://gitlab.x/Roteamento/backoffice/-/merge_requests/2368", Label: "backoffice-2368", Status: session.StatusActive,
	}}
	m, _ := newWorkspaceModel(t, config.Config{}, sessions)
	src := &pathStatusSource{gitlabSource: m.glSrc}
	m.glSrc = src
	m.fetch.gl = &gitlab.Summary{}
	m.live.mrStatus["backoffice!2368"] = &gitlab.MRStatus{State: "opened", DetailedMergeStatus: "mergeable", BlockingDiscussionsResolved: true}
	cmd := m.fetchMRStatus()
	if cmd == nil {
		t.Fatal("deveria consultar o MR que saiu das listas")
	}
	mm, _ := m.Update(cmd())
	m = mm.(Model)
	if len(src.asked) != 1 || src.asked[0] != "Roteamento/backoffice!2368" {
		t.Fatalf("consultas = %v", src.asked)
	}
	if items := m.staleItems(); len(items) != 1 {
		t.Fatalf("deveria aparecer para limpar (🧹): %v", items)
	}
	if m.fetchMRStatus() != nil {
		t.Fatal("estado final já lido não deveria ser consultado de novo")
	}
}
