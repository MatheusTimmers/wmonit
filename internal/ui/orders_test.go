package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/demo"
	"github.com/timmers/wmonit/internal/history"
	"github.com/timmers/wmonit/internal/jira"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/tasks"
	"github.com/timmers/wmonit/internal/wsctl"
)

// Pedido de criação vindo de fora (wmonit ws create / MCP): cria a sessão
// pelo mesmo caminho do formulário; repo ou modo inválido volta como erro.
func TestCreateOrder(t *testing.T) {
	sources := t.TempDir()
	repo := filepath.Join(sources, "svc")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRepo(t, repo)
	dir := t.TempDir()
	store, _ := tasks.LoadFrom(dir)
	hist, _ := history.LoadFrom(dir)
	sess, _ := session.LoadFrom(dir)
	cfg := config.Config{Claude: config.Claude{SourcesDir: sources, WorktreesDir: t.TempDir()}}
	m := New(cfg, store, hist, sess, demo.GitLabSource{}, demo.JiraSource{}, demo.NewHerdr(), "")
	orders := m.ordersDir()
	if err := os.MkdirAll(orders, 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := jira.Issue{Key: "ROT-7", Summary: "Order not found", Type: "Chamado"}
	answer := func(id string) wsctl.Result {
		t.Helper()
		r, err := wsctl.Wait(orders, id, time.Second, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	_, cmd := m.createFromOrder(createOrderMsg{o: wsctl.Order{ID: "1", Repo: "nada"}, item: focusItem{issue: &ticket}})
	if r := answer("1"); cmd != nil || !strings.Contains(r.Err, "svc") {
		t.Fatalf("repo inválido deveria listar os repos: %+v", r)
	}
	_, _ = m.createFromOrder(createOrderMsg{o: wsctl.Order{ID: "2", Repo: "svc", Mode: session.ModeReview}, item: focusItem{issue: &ticket}})
	if r := answer("2"); !strings.Contains(r.Err, "modo") {
		t.Fatalf("review numa issue deveria ser recusado: %+v", r)
	}

	next, cmd := m.createFromOrder(createOrderMsg{o: wsctl.Order{ID: "3", Repo: "SVC", Text: "olhar o log do hades"}, item: focusItem{issue: &ticket}})
	if cmd == nil {
		t.Fatal("criação válida sem comando")
	}
	msg, ok := cmd().(sessSavedMsg)
	if !ok || msg.err != nil {
		t.Fatalf("criação = %+v", msg)
	}
	if r := answer("3"); r.Err != "" || !strings.Contains(r.Info, "criado") {
		t.Fatalf("resposta = %+v", r)
	}
	s := msg.sess
	if s.Service != "svc" || s.Mode != session.ModeTicket || s.UserNote != "olhar o log do hades" || s.Title != "Order not found" {
		t.Fatalf("sessão = %+v", s)
	}

	m = next.(Model)
	m.sess.Sessions = append(m.sess.Sessions, s)
	_, _ = m.createFromOrder(createOrderMsg{o: wsctl.Order{ID: "4", Repo: "svc"}, item: focusItem{issue: &ticket}})
	if r := answer("4"); !strings.Contains(r.Err, "já existe") {
		t.Fatalf("segunda criação da mesma tarefa deveria ser recusada: %+v", r)
	}
}

// O pedido de send vai para a fila da sessão (PendingPrompt), gravada; com
// pedido já esperando, recusa em vez de sobrescrever; workspace fechado
// reabre com o pedido.
func TestSendOrder(t *testing.T) {
	dir := t.TempDir()
	store, _ := tasks.LoadFrom(dir)
	hist, _ := history.LoadFrom(dir)
	sess, _ := session.LoadFrom(dir)
	sess.Add(session.Session{ID: "open", Key: "ROT-1", Label: "rot-1", Workspace: "w1", Agent: "rot-1", Status: session.StatusActive})
	sess.Add(session.Session{ID: "busy", Key: "ROT-2", Label: "rot-2", Workspace: "w2", Agent: "rot-2", Status: session.StatusActive, PendingPrompt: "antigo"})
	sess.Add(session.Session{ID: "closed", Key: "ROT-3", Label: "rot-3", Status: session.StatusActive})
	m := New(config.Config{}, store, hist, sess, demo.GitLabSource{}, demo.JiraSource{}, demo.NewHerdr(), "")
	orders := m.ordersDir()
	answer := func(id string) wsctl.Result {
		t.Helper()
		r, err := wsctl.Wait(orders, id, time.Second, time.Second)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return r
	}
	put := func(id, session, text string) {
		t.Helper()
		if err := wsctl.Put(orders, wsctl.Order{ID: id, Action: wsctl.ActSend, Session: session, Text: text, Asked: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}

	put("a", "open", "  /mr-comments-apply ")
	put("b", "busy", "novo")
	put("c", "open", " ")
	m.runOrders()

	if r := answer("a"); r.Err != "" || !strings.Contains(r.Info, "fila de rot-1") {
		t.Errorf("open: %+v", r)
	}
	if s, _ := m.sess.Get("open"); s.PendingPrompt != "/mr-comments-apply" {
		t.Errorf("PendingPrompt = %q", s.PendingPrompt)
	}
	if r := answer("b"); !strings.Contains(r.Err, "já tem um pedido") {
		t.Errorf("busy: %+v", r)
	}
	if s, _ := m.sess.Get("busy"); s.PendingPrompt != "antigo" {
		t.Errorf("pedido esperando foi sobrescrito: %q", s.PendingPrompt)
	}
	if r := answer("c"); r.Err != "pedido vazio" {
		t.Errorf("vazio: %+v", r)
	}
	reloaded, _ := session.LoadFrom(dir)
	if s, _ := reloaded.Get("open"); s.PendingPrompt != "/mr-comments-apply" {
		t.Errorf("fila não foi gravada: %q", s.PendingPrompt)
	}

	closed, _ := m.sess.Get("closed")
	if cmd := m.sendOrder(closed, wsctl.Order{ID: "d", Text: "rebase da ROT-3"}); cmd == nil {
		t.Error("workspace fechado deveria reabrir")
	}
	if s, _ := m.sess.Get("closed"); s.PendingPrompt != "rebase da ROT-3" {
		t.Errorf("closed PendingPrompt = %q", s.PendingPrompt)
	}
}

// send com ação: o wmonit monta o pedido do menu do Claude (com as travas e
// os dados da sessão) e recusa a ação que não cabe no workspace.
func TestSendOrderAction(t *testing.T) {
	dir := t.TempDir()
	store, _ := tasks.LoadFrom(dir)
	hist, _ := history.LoadFrom(dir)
	sess, _ := session.LoadFrom(dir)
	sess.Add(session.Session{ID: "rev", Key: "hades!10169", MR: "roteamento/hades!10169", Kind: session.KindMR, Mode: session.ModeReview, Label: "hades-10169", Workspace: "w1", Agent: "hades-10169", Status: session.StatusActive, ReviewedSHA: "abc123def4567890"})
	sess.Add(session.Session{ID: "own", Key: "ROT-2", Issue: "ROT-2", Kind: session.KindIssue, Label: "rot-2", Workspace: "w2", Agent: "rot-2", Status: session.StatusActive})
	m := New(config.Config{}, store, hist, sess, demo.GitLabSource{}, demo.JiraSource{}, demo.NewHerdr(), "")
	orders := m.ordersDir()
	put := func(id, session, skill, text string) {
		t.Helper()
		if err := wsctl.Put(orders, wsctl.Order{ID: id, Action: wsctl.ActSend, Session: session, Skill: skill, Text: text, Asked: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	put("a", "rev", "/review-theirs", "")
	put("b", "own", "review-theirs", "")
	put("c", "own", "jira-task", "foco no prazo")
	m.runOrders()

	if r, _ := wsctl.Wait(orders, "a", time.Second, time.Second); r.Err != "" {
		t.Fatalf("review-theirs na revisão: %+v", r)
	}
	if s, _ := m.sess.Get("rev"); !strings.Contains(s.PendingPrompt, "/review-theirs") || !strings.Contains(s.PendingPrompt, "abc123def456") {
		t.Errorf("pedido sem o commit da revisão anterior: %q", s.PendingPrompt)
	}
	if r, _ := wsctl.Wait(orders, "b", time.Second, time.Second); !strings.Contains(r.Err, "não cabe") || !strings.Contains(r.Err, "review-mine") {
		t.Errorf("review-theirs em trabalho próprio deveria ser recusado listando as que cabem: %+v", r)
	}
	if s, _ := m.sess.Get("own"); !strings.Contains(s.PendingPrompt, "/jira-task na issue ROT-2") || !strings.HasSuffix(s.PendingPrompt, "foco no prazo") {
		t.Errorf("ação + complemento: %q", s.PendingPrompt)
	}
}
