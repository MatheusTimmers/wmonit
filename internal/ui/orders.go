package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/fsnotify/fsnotify"

	"github.com/timmers/wmonit/internal/jira"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/worktree"
	"github.com/timmers/wmonit/internal/wsctl"
)

// orderMaxAge descarta pedido que o `wmonit ws` já deu por perdido.
const orderMaxAge = 10 * time.Second

type ordersMsg struct{}

func (m Model) ordersDir() string { return wsctl.Dir(m.sess.Dir()) }

// watchOrders avisa quando o `wmonit ws` deixa um pedido de sleep/remove; o
// primeiro aviso cobre o pedido deixado antes do wmonit abrir.
func (m Model) watchOrders() tea.Cmd {
	dir := m.ordersDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	if err := w.Add(dir); err != nil {
		w.Close()
		return nil
	}
	ch := m.live.ch
	kick := func() {
		select {
		case ch <- ordersMsg{}:
		default:
		}
	}
	go func() {
		defer w.Close()
		kick()
		for {
			select {
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if strings.HasSuffix(ev.Name, ".order") && ev.Has(fsnotify.Create|fsnotify.Write|fsnotify.Rename) {
					kick()
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()
	return nil
}

// runOrders executa os pedidos pelo mesmo caminho das teclas e devolve o
// resultado a quem pediu.
func (m Model) runOrders() tea.Cmd {
	dir := m.ordersDir()
	var cmds []tea.Cmd
	for _, o := range wsctl.Take(dir, orderMaxAge) {
		switch o.Action {
		case wsctl.ActTaskAdd, wsctl.ActTaskDone:
			_ = wsctl.Done(dir, o.ID, m.taskOrder(o))
			continue
		case wsctl.ActCreate:
			cmds = append(cmds, m.resolveCreate(o))
			continue
		case wsctl.ActReopen:
			if cmd := m.reopenOrder(o); cmd != nil {
				cmds = append(cmds, answerOrder(dir, o.ID, cmd))
			}
			continue
		}
		s, ok := m.sess.Get(o.Session)
		if !ok || !s.Active() {
			_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: "workspace não está mais no wmonit"})
			continue
		}
		var cmd tea.Cmd
		switch o.Action {
		case wsctl.ActSleep:
			cmd = m.sleepCmd(s)
		case wsctl.ActRemove:
			cmd = m.removeCmd(s, o.Discard)
		case wsctl.ActArchive:
			cmd = m.archiveCmd(s)
		case wsctl.ActShip:
			cmd = m.shipCmd(s)
		case wsctl.ActSend:
			if cmd = m.sendOrder(s, o); cmd == nil {
				continue
			}
		default:
			_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: "ação desconhecida: " + o.Action})
			continue
		}
		cmds = append(cmds, answerOrder(dir, o.ID, cmd))
	}
	return tea.Batch(cmds...)
}

// sendOrder põe o pedido na fila do Claude do workspace — o mesmo
// PendingPrompt da criação: o poll entrega quando o agent fica livre.
// Workspace adormecido reabre com o pedido como primeira mensagem. Pedido
// já esperando é recusado em vez de sobrescrito. Sem nada a esperar,
// responde direto e devolve nil.
func (m Model) sendOrder(s session.Session, o wsctl.Order) tea.Cmd {
	dir := m.ordersDir()
	text := strings.TrimSpace(o.Text)
	if o.Skill != "" {
		a, ok := m.skillAction(s, o.Skill)
		if !ok {
			_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: fmt.Sprintf("ação %q não cabe em %s — cabem: %s (ou mande texto)",
				o.Skill, s.Name(), strings.Join(m.skillActionIDs(s), ", "))})
			return nil
		}
		text = strings.TrimSpace(a.Text + "\n" + text)
	}
	switch {
	case text == "":
		_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: "pedido vazio"})
		return nil
	case s.PendingPrompt != "":
		_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: s.Name() + " já tem um pedido esperando entrega — repita depois que ele for entregue"})
		return nil
	}
	m.sess.Update(s.ID, func(x *session.Session) { x.PendingPrompt = text })
	m.save(m.sess.Save())
	s.PendingPrompt = text
	if s.Workspace == "" {
		return m.reopenCmd(s)
	}
	info := "pedido na fila de " + s.Name() + ": entregue quando o Claude dele ficar livre"
	if _, ok := m.sui.snap.AgentIn(s.Workspace); !ok && m.sui.snap.Online() {
		info += " — mas não há Claude rodando nesse workspace: abra-o no herdr para o pedido sair"
	}
	_ = wsctl.Done(dir, o.ID, wsctl.Result{Info: info})
	return nil
}

// skillAction acha a ação pronta pelo id (com ou sem a /).
func (m Model) skillAction(s session.Session, id string) (skillAction, bool) {
	id = strings.TrimPrefix(strings.TrimSpace(id), "/")
	for _, a := range m.skillActions(s) {
		if strings.EqualFold(a.ID, id) {
			return a, true
		}
	}
	return skillAction{}, false
}

// reopenOrder reabre a tarefa pelo mesmo caminho da tecla a: a adormecida
// volta ao herdr, a arquivada recria o worktree e a conversa. Sem nada a
// fazer, responde direto e devolve nil.
func (m Model) reopenOrder(o wsctl.Order) tea.Cmd {
	dir := m.ordersDir()
	s, ok := m.sess.Get(o.Session)
	switch {
	case ok && s.Archived():
		return m.restoreCmd(s)
	case ok && s.Active() && s.Workspace == "":
		return m.reopenCmd(s)
	case ok && s.Active():
		_ = wsctl.Done(dir, o.ID, wsctl.Result{Info: s.Name() + " já está aberto no herdr"})
	default:
		_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: "workspace não está mais no wmonit"})
	}
	return nil
}

// taskOrder adiciona ou conclui uma tarefa manual. Concluir acha a tarefa
// pendente por um trecho do texto; mais de uma batendo é recusado.
func (m Model) taskOrder(o wsctl.Order) wsctl.Result {
	text := strings.TrimSpace(o.Text)
	if text == "" {
		return wsctl.Result{Err: "texto da tarefa vazio"}
	}
	if o.Action == wsctl.ActTaskAdd {
		if err := m.store.Add(text); err != nil {
			return wsctl.Result{Err: err.Error()}
		}
		if err := m.store.Save(); err != nil {
			return wsctl.Result{Err: err.Error()}
		}
		return wsctl.Result{Info: "tarefa adicionada: " + m.store.Tasks[len(m.store.Tasks)-1].Text}
	}
	hit := -1
	for i, t := range m.store.Tasks {
		if t.Done || !strings.Contains(strings.ToLower(t.Text), strings.ToLower(text)) {
			continue
		}
		if hit >= 0 {
			return wsctl.Result{Err: fmt.Sprintf("%q bate com mais de uma tarefa pendente — use um trecho maior", text)}
		}
		hit = i
	}
	if hit < 0 {
		return wsctl.Result{Err: fmt.Sprintf("nenhuma tarefa pendente com %q", text)}
	}
	done := m.store.Tasks[hit].Text
	m.store.ToggleAt(hit)
	if err := m.store.Save(); err != nil {
		return wsctl.Result{Err: err.Error()}
	}
	return wsctl.Result{Info: "tarefa concluída: " + done}
}

func answerOrder(dir, id string, cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		msg := cmd()
		var r wsctl.Result
		switch a := msg.(type) {
		case sessActionMsg:
			r = wsctl.Result{Info: ansi.Strip(a.info)}
			if a.err != nil {
				r = wsctl.Result{Err: a.err.Error()}
			}
		case shippedMsg:
			r = wsctl.Result{Info: ansi.Strip(a.info)}
			if a.err != nil {
				r = wsctl.Result{Err: a.err.Error()}
			}
		case sessSavedMsg:
			r = wsctl.Result{Info: ansi.Strip(a.info)}
			switch {
			case a.err != nil:
				r = wsctl.Result{Err: a.err.Error()}
			case a.sess.Err != "":
				r = wsctl.Result{Err: a.sess.Label + " aberto, mas: " + a.sess.Err}
			}
		default:
			return msg
		}
		_ = wsctl.Done(dir, id, r)
		return msg
	}
}

// createOrderMsg leva o pedido de criação, já com a issue/MR achada, de volta
// à UI: só ela escolhe o rótulo e grava a sessão.
type createOrderMsg struct {
	o    wsctl.Order
	item focusItem
}

// resolveCreate acha a issue ou o MR do pedido. Issue fora da lista do
// usuário (chamado de outro time) vem do Jira, com título e tipo — o tipo
// decide o modo "analisar chamado".
func (m Model) resolveCreate(o wsctl.Order) tea.Cmd {
	dir := m.ordersDir()
	target := strings.TrimRight(strings.TrimSpace(o.Target), "/")
	if mr, ok := m.findMR(target); ok {
		return func() tea.Msg { return createOrderMsg{o: o, item: focusItem{mr: &mr}} }
	}
	key := openKey.FindString(target)
	if key == "" || strings.Contains(target, "merge_requests") {
		_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: "não reconheci " + target + " como issue nem como MR aberto ou em revisão pendente"})
		return nil
	}
	if m.fetch.ji != nil {
		for _, is := range m.fetch.ji.Open {
			if is.Key == key {
				return func() tea.Msg { return createOrderMsg{o: o, item: focusItem{issue: &is}} }
			}
		}
	}
	ji := m.jiSrc
	return func() tea.Msg {
		issue := jira.Issue{Key: key, Summary: key}
		if ji != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			det, err := ji.IssueDetail(ctx, key)
			if err != nil {
				_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: key + ": " + err.Error()})
				return nil
			}
			issue.Summary, issue.Type = det.Summary, det.Type
		}
		return createOrderMsg{o: o, item: focusItem{issue: &issue}}
	}
}

// createFromOrder cria o workspace como o formulário faria, com o repo e o
// modo do pedido no lugar das escolhas da tela.
func (m Model) createFromOrder(msg createOrderMsg) (tea.Model, tea.Cmd) {
	o := msg.o
	dir := m.ordersDir()
	fail := func(err string) (tea.Model, tea.Cmd) {
		_ = wsctl.Done(dir, o.ID, wsctl.Result{Err: err})
		return m, nil
	}
	sess, guess, create := m.newSessionFromItem(&msg.item)
	if sess.Branch == "" {
		return fail("MR sem branch de origem")
	}
	if m.sess.HasActiveFor(sess.Key) {
		return fail("já existe workspace ativo para " + sess.Key + " — use ws open")
	}
	services, err := worktree.DetectServices(m.cfg.Claude.SourcesDir)
	if err != nil {
		return fail(err.Error())
	}
	repo := o.Repo
	if repo == "" {
		repo = guess
	}
	sess.Service = ""
	for _, s := range services {
		if strings.EqualFold(s, repo) {
			sess.Service = s
		}
	}
	if sess.Service == "" {
		return fail(fmt.Sprintf("diga o repo (%q não é um repositório de %s): %s", repo, m.cfg.Claude.SourcesDir, strings.Join(services, ", ")))
	}
	if o.Mode != "" {
		switch {
		case o.Mode == session.ModeImplement, o.Mode == session.ModeApplyReview, o.Mode == session.ModeSelfReview,
			o.Mode == session.ModeReview && sess.Kind == session.KindMR,
			o.Mode == session.ModeTicket && sess.Kind == session.KindIssue:
			sess.Mode = o.Mode
		default:
			return fail("modo " + o.Mode + " não serve para " + sess.Key)
		}
	}
	if sess.Mode == "" {
		sess.Mode = session.ModeImplement
	}
	sess.UserNote = strings.TrimSpace(o.Text)
	if other, ok := m.sess.ActiveOnBranch(sess.Service, sess.Branch); ok {
		return fail(other.Name() + " já está na branch " + sess.Branch + " em " + sess.Service)
	}
	next, cmd := m.launchCreate(pendingSession{sess: sess, createBranch: create}, !o.NoSend)
	return next, answerOrder(dir, o.ID, cmd)
}
