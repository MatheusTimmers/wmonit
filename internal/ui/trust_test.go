package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/session"
)

func TestHubRequestSurvivesRestart(t *testing.T) {
	m, _ := newWorkspaceModel(t, config.Config{}, nil)
	asked := time.Now().Add(-time.Minute)
	if err := hub.SaveRequest(m.hubDir(), hub.Request{Asked: asked, Pending: true}); err != nil {
		t.Fatal(err)
	}
	again := New(m.cfg, m.store, m.hist, m.sess, m.glSrc, m.jiSrc, m.hr, "")
	if !again.sui.hubWaiting || !again.sui.hubPending || !again.sui.hubAsked.Equal(asked) {
		t.Fatalf("pedido não foi retomado: %+v", again.sui)
	}

	if err := hub.SaveRequest(m.hubDir(), hub.Request{Asked: time.Now().Add(-2 * time.Hour), Pending: true}); err != nil {
		t.Fatal(err)
	}
	old := New(m.cfg, m.store, m.hist, m.sess, m.glSrc, m.jiSrc, m.hr, "")
	if old.sui.hubWaiting {
		t.Fatal("pedido antigo demais não deveria ficar esperando")
	}
}

func TestTrustPrompt(t *testing.T) {
	sessions := []session.Session{{ID: "s1", Key: "ROT-512", Label: "rot-512", Workspace: "w1", Agent: "rot-512", Status: session.StatusActive}}
	m, h := newWorkspaceModel(t, config.Config{}, sessions)
	mm, _ := m.Update(trustProbeMsg{agent: "rot-512", keys: []string{"down", "enter"}})
	m = mm.(Model)
	if out := m.render(); !strings.Contains(out, "confiar na pasta") {
		t.Fatalf("a linha deveria pedir a confirmação:\n%s", out)
	}
	for i, r := range m.wsRows() {
		if r.kind == rowSession {
			m.cursor = i
		}
	}
	m, _ = press(t, m, runes("c"))
	m, cmd := press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("confirmar a pasta no menu do Claude deveria confirmar")
	}
	m = deliver(t, m, cmd)
	if _, still := m.sui.trust["rot-512"]; still || !strings.Contains(m.sui.info, "pasta confirmada") {
		t.Fatalf("info = %q", m.sui.info)
	}

	mm, cmd = m.Update(trustProbeMsg{agent: hub.HubAgent, keys: []string{"enter"}})
	if cmd == nil || !strings.Contains(mm.(Model).sui.info, "confirmando a pasta") {
		t.Fatal("a pasta das pendências é do wmonit: confirma sozinho")
	}
	_ = h
}

// Worktree criado pelo wmonit (dentro de worktrees_dir) é confirmado sozinho;
// pasta de fora continua esperando o a.
func TestTrustAutoForOwnWorktree(t *testing.T) {
	wt := t.TempDir()
	sessions := []session.Session{
		{ID: "s1", Key: "ROT-512", Label: "rot-512", Kind: session.KindIssue, Workspace: "w1", Agent: "rot-512", Status: session.StatusActive, Repo: `C:\Fontes\svc`, Worktree: wt + `\ROT-1-x`},
		{ID: "s2", Key: "ROT-9470", Label: "hades-9470", Kind: session.KindIssue, Workspace: "w2", Agent: "hades-9470", Status: session.StatusActive, Repo: `C:\Fontes\svc`, Worktree: `C:\outro\ROT-2`},
	}
	m, _ := newWorkspaceModel(t, config.Config{Claude: config.Claude{WorktreesDir: wt}}, sessions)
	mm, cmd := m.Update(trustProbeMsg{agent: "rot-512", keys: []string{"enter"}})
	if cmd == nil || !strings.Contains(mm.(Model).sui.info, "confirmando a pasta no Claude de rot-512") {
		t.Fatalf("worktree do wmonit deveria confirmar sozinho: %q", mm.(Model).sui.info)
	}
	mm, cmd = mm.(Model).Update(trustProbeMsg{agent: "hades-9470", keys: []string{"enter"}})
	if _, waiting := mm.(Model).sui.trust["hades-9470"]; cmd != nil || !waiting {
		t.Fatal("pasta fora de worktrees_dir deveria esperar o a")
	}
}

func TestClaudeMenuOffersSkills(t *testing.T) {
	sessions := []session.Session{{ID: "s1", Key: "ROT-512", Issue: "ROT-512", Kind: session.KindIssue, Label: "rot-512", Workspace: "w1", Agent: "rot-512", Status: session.StatusActive}}
	m, _ := newWorkspaceModel(t, config.Config{}, sessions)
	for i, r := range m.wsRows() {
		if r.kind == rowSession {
			m.cursor = i
		}
	}
	m, _ = press(t, m, runes("c"))
	all := strings.Join(m.sui.pick.values, "\n")
	for _, want := range []string{"/review-mine", "/static-test", "/runtime-test", "/jira-task na issue ROT-512"} {
		if !strings.Contains(all, want) {
			t.Errorf("menu do Claude sem %s: %v", want, m.sui.pick.values)
		}
	}
	if strings.Contains(all, "/review-theirs") {
		t.Errorf("trabalho próprio não oferece review-theirs: %v", m.sui.pick.values)
	}
}

// Bloqueio num worktree do wmonit segura o aviso até ler a tela: diálogo de
// confiar na pasta → confirma sem avisar; outra coisa → avisa.
func TestHeldAlertOnlyWhenNotTrust(t *testing.T) {
	wt := t.TempDir()
	sessions := []session.Session{{ID: "s1", Key: "ROT-512", Label: "rot-512", Kind: session.KindIssue, Workspace: "w1", Agent: "rot-512", Status: session.StatusActive, Repo: `C:\Fontes\svc`, Worktree: wt + `\ROT-1-x`}}
	m, _ := newWorkspaceModel(t, config.Config{Claude: config.Claude{WorktreesDir: wt}}, sessions)

	m.sui.heldAlert["rot-512"] = "rot-512"
	mm, cmd := m.Update(trustProbeMsg{agent: "rot-512", keys: []string{"enter"}})
	if cmd == nil || !strings.Contains(mm.(Model).sui.info, "confirmando a pasta") {
		t.Fatal("diálogo de confiança deveria ser confirmado")
	}
	if _, still := mm.(Model).sui.heldAlert["rot-512"]; still {
		t.Fatal("aviso segurado deveria ser descartado")
	}

	m = mm.(Model)
	m.sui.heldAlert["rot-512"] = "rot-512"
	mm, cmd = m.Update(trustProbeMsg{agent: "rot-512"})
	if cmd == nil {
		t.Fatal("bloqueio que não é o diálogo de confiança deveria avisar")
	}
	if _, still := mm.(Model).sui.heldAlert["rot-512"]; still {
		t.Fatal("aviso segurado deveria sair depois de avisar")
	}
}
