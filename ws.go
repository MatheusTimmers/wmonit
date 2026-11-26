package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/timmers/wmonit/internal/atencao"
	"github.com/timmers/wmonit/internal/attach"
	"github.com/timmers/wmonit/internal/claude"
	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/herdr"
	"github.com/timmers/wmonit/internal/hoje"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/notas"
	"github.com/timmers/wmonit/internal/paths"
	"github.com/timmers/wmonit/internal/plugin"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/tasks"
	"github.com/timmers/wmonit/internal/worktree"
	"github.com/timmers/wmonit/internal/wsctl"
)

const wsUsage = `uso: wmonit ws <comando> [workspace] [--json]
  info [ws]                  Mostra a tarefa do workspace
  list                       Lista os workspaces ativos e o que espera você
  pending                    Lista as issues e os MRs sem workspace
  note [ws] -m "texto" [--kind k] [--replaces id]
                             Anota o que foi feito/decidido (sem -m lê da entrada)
  notes [ws] [--all]         Mostra as anotações da tarefa
  search "texto" [--task t] [--service s] [--kind k]
                             Pesquisa as anotações de todas as tarefas
  migrate-notes              Importa as anotações do formato antigo (.md)
  open <chave|link>          Foca, reabre ou restaura a tarefa, ou abre a criação
  create <chave|link> [--repo r] [--mode m] [-m "nota"] [--no-send]
                             Cria o workspace da tarefa
  send <ws> [--action a] [-m "pedido"]
                             Entrega um pedido ao Claude do workspace
  ship [ws]                  Envia a branch e cria/atualiza o MR
  sleep [ws]                 Adormece o workspace
  archive [ws]               Arquiva o workspace
  remove [ws] [--discard]    Remove o workspace
  event stop|notify|prompt   Recebe os hooks do Claude Code (entrada JSON)`

// Tempo para o wmonit aberto pegar o pedido, e para terminar de executá-lo
// (remover um worktree com submodules demora; ship faz push).
const (
	wsPickup      = 5 * time.Second
	wsSleepTotal  = 30 * time.Second
	wsRemoveTotal = 3 * time.Minute
	wsTaskTotal   = 10 * time.Second
)

type wsInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"`
	Mode       string `json:"mode"`
	Service    string `json:"service,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	Issue      string `json:"issue,omitempty"`
	IssueURL   string `json:"issue_url,omitempty"`
	JiraStatus string `json:"jira_status,omitempty"`
	MR         string `json:"mr,omitempty"`
	MRURL      string `json:"mr_url,omitempty"`
	MRStatus   string `json:"mr_status,omitempty"`
	Commits    int    `json:"commits"`
	Dirty      int    `json:"dirty"`
	Open       bool   `json:"open"`
	Agent      string `json:"agent,omitempty"`
	Waiting    string `json:"waiting,omitempty"`
	Estado     string `json:"estado,omitempty"`
}

// wsAPI são as operações de `wmonit ws`, usadas pela linha de comando e pelo
// MCP. Leituras vão direto aos arquivos; o que muda sessão ou tarefa vira
// pedido ao wmonit aberto (wsctl), o único que grava sessions.json.
type wsAPI struct {
	cfg   config.Config
	hc    hub.Backend
	store *session.Store
	cwd   string
	wsID  string
	// progress recebe avisos antes de esperas longas.
	progress func(string)
}

func newWSAPI(cfg config.Config) (*wsAPI, error) {
	store, err := session.Load()
	if err != nil {
		return nil, err
	}
	cwd, _ := os.Getwd()
	return &wsAPI{cfg: cfg, hc: newHerdr(cfg), store: store, cwd: cwd, wsID: os.Getenv("HERDR_WORKSPACE_ID"), progress: func(string) {}}, nil
}

func (a *wsAPI) resolve(target string) (session.Session, error) {
	return wsctl.Resolve(a.store.Sessions, target, a.wsID, a.cwd)
}

// wsCommand atende `wmonit ws`: o workspace do herdr de onde se chama (ou o
// nomeado) visto e acionado de dentro dele.
func wsCommand(cfg config.Config, args []string) {
	var sub, target, text, repo, mode, kind, task, service, action string
	var asJSON, discard, hasText, noSend, all bool
	var replaces int64
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			asJSON = true
		case a == "--discard":
			discard = true
		case a == "--no-send":
			noSend = true
		case a == "--all":
			all = true
		case a == "--kind" && i+1 < len(args):
			i++
			kind = args[i]
		case a == "--task" && i+1 < len(args):
			i++
			task = args[i]
		case a == "--service" && i+1 < len(args):
			i++
			service = args[i]
		case a == "--replaces" && i+1 < len(args):
			i++
			n, perr := strconv.ParseInt(strings.TrimPrefix(args[i], "#"), 10, 64)
			if perr != nil {
				die(fmt.Errorf("--replaces espera o número da nota: %q", args[i]))
			}
			replaces = n
		case a == "--action" && i+1 < len(args):
			i++
			action = args[i]
		case a == "--repo" && i+1 < len(args):
			i++
			repo = args[i]
		case a == "--mode" && i+1 < len(args):
			i++
			mode = args[i]
		case a == "-m" && i+1 < len(args):
			i++
			text, hasText = args[i], true
		case strings.HasPrefix(a, "-"):
			die(fmt.Errorf("opção desconhecida %q\n%s", a, wsUsage))
		case sub == "":
			sub = a
		case target == "":
			target = a
		default:
			die(errors.New(wsUsage))
		}
	}
	api, err := newWSAPI(cfg)
	if err != nil {
		die(err)
	}
	if sub == "event" {
		// Hook do Claude Code: nunca falha nem escreve, para não atrapalhar a
		// conversa (fora de um workspace do wmonit não faz nada).
		api.event(target, os.Stdin)
		return
	}
	api.progress = func(s string) { fmt.Println(s) }
	var out string
	switch sub {
	case "info":
		var in wsInfo
		if in, err = api.info(target); err == nil {
			out, err = render(in, asJSON, formatInfo)
		}
	case "list":
		var list []wsInfo
		if list, err = api.list(); err == nil {
			out, err = render(list, asJSON, formatList)
		}
	case "pending":
		var p wsPending
		if p, err = api.pending(); err == nil {
			out, err = render(p, asJSON, formatPending)
		}
	case "note":
		if !hasText {
			data, _ := io.ReadAll(os.Stdin)
			text = string(data)
		}
		out, err = api.note(target, text, kind, replaces)
	case "notes":
		out, err = api.notes(target, all)
	case "search":
		out, err = api.search(notas.Query{Text: target, Task: task, Service: service, Kind: kind})
	case "migrate-notes":
		out, err = api.migrateNotes()
	case "open":
		out, err = api.open(target)
	case "create":
		out, err = api.create(wsctl.Order{Target: target, Repo: repo, Mode: mode, Text: text, NoSend: noSend})
	case "send":
		if !hasText && action == "" {
			data, _ := io.ReadAll(os.Stdin)
			text = string(data)
		}
		out, err = api.sendPrompt(target, action, text)
	case "ship":
		out, err = api.order(target, wsctl.ActShip, false)
	case "sleep":
		out, err = api.order(target, wsctl.ActSleep, false)
	case "remove":
		out, err = api.order(target, wsctl.ActRemove, discard)
	case "archive":
		out, err = api.order(target, wsctl.ActArchive, false)
	default:
		err = errors.New(wsUsage)
	}
	if err != nil {
		die(err)
	}
	fmt.Println(out)
}

func render[T any](v T, asJSON bool, format func(T) string) (string, error) {
	if !asJSON {
		return format(v), nil
	}
	data, err := json.Marshal(v)
	return string(data), err
}

func (a *wsAPI) workspaces() []herdr.Workspace {
	list, _ := a.hc.Workspaces()
	return list
}

func openWorkspace(list []herdr.Workspace, s session.Session) (herdr.Workspace, bool) {
	for _, w := range list {
		if (s.Workspace != "" && w.ID == s.Workspace) || (s.Label != "" && strings.EqualFold(w.Label, s.Label)) {
			return w, true
		}
	}
	return herdr.Workspace{}, false
}

func (a *wsAPI) info(target string) (wsInfo, error) {
	s, err := a.resolve(target)
	if err != nil {
		return wsInfo{}, err
	}
	in := collectInfo(a.cfg, a.workspaces(), s)
	if g, err := worktree.Inspect(in.Worktree); err == nil {
		in.Commits, in.Dirty = len(g.Commits), len(g.Dirty)
	}
	return in, nil
}

func collectInfo(cfg config.Config, list []herdr.Workspace, s session.Session) wsInfo {
	in := wsInfo{
		ID: s.ID, Name: s.Name(), Title: s.Title, Mode: s.ModeLabel(),
		Service: s.Service, Branch: s.Branch, Worktree: hub.Dir(s),
		Issue: s.IssueKey(), MR: s.MRRef(),
	}
	if in.Issue != "" && cfg.Jira.URL != "" {
		in.IssueURL = strings.TrimRight(cfg.Jira.URL, "/") + "/browse/" + in.Issue
	}
	if s.Kind == session.KindMR {
		in.MRURL = s.URL
	}
	// Status do Jira e do MR: o que o wmonit aberto publicou no workspace,
	// sem consultar Jira/GitLab de novo.
	if w, ok := openWorkspace(list, s); ok {
		in.Open = true
		in.Agent = w.AgentStatus
		in.JiraStatus = w.Tokens["wm_jira"]
		in.MRStatus = w.Tokens["wm_todo"]
		if v := w.Tokens["wm_mr"]; v != "" {
			in.MR = v
		}
		if v := w.Tokens["wm_mr_url"]; v != "" {
			in.MRURL = v
		}
	}
	return in
}

// list traz os workspaces ativos do wmonit, os que esperam você primeiro.
func (a *wsAPI) list() ([]wsInfo, error) {
	snap := hub.Poll(a.hc)
	queue := plugin.Queue(snap, a.store.Sessions, atencao.List(atencao.Dir(a.store.Dir())))
	rank := map[string]int{}
	var out []wsInfo
	estados := notas.Estados(a.store.Dir())
	for i, w := range queue {
		if w.Session != "" {
			rank[w.Session] = i + 1
		}
	}
	for _, s := range a.store.Sessions {
		if !s.Active() {
			continue
		}
		in := collectInfo(a.cfg, snap.Workspaces, s)
		in.Estado = estados[notas.Key(s)]
		if i := rank[s.ID]; i > 0 {
			w := queue[i-1]
			in.Waiting = waitingText(w)
		}
		out = append(out, in)
	}
	pos := func(in wsInfo) int {
		if i := rank[in.ID]; i > 0 {
			return i
		}
		return len(queue) + 1
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && pos(out[j]) < pos(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

func waitingText(w plugin.Waiting) string {
	var what string
	switch w.Rank {
	case 0:
		what = "o Claude pede você"
	case 1:
		what = "novidade"
	default:
		what = "o Claude terminou"
	}
	if w.Text != "" {
		what += ": " + w.Text
	}
	return what
}

var mrRefPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+![0-9]+$`)

// noteTarget resolve de quem é a nota. O workspace (ativo, adormecido ou
// arquivado) dá task, MR, serviço e branch; sem workspace, a chave do Jira
// ou a referência do MR valem sozinhas — as notas da tarefa existem antes e
// depois do workspace.
func (a *wsAPI) noteTarget(target string) (notas.Note, error) {
	s, err := a.resolve(target)
	if err == nil {
		return notas.FromSession(s), nil
	}
	t := strings.TrimSpace(target)
	if t == "" {
		return notas.Note{}, err
	}
	if found, ferr := wsctl.Find(a.store.Sessions, t); ferr == nil {
		return notas.FromSession(found), nil
	}
	switch {
	case session.IsJiraKey(t):
		return notas.Note{Task: t}, nil
	case mrRefPattern.MatchString(t):
		// MR sem sessão (o workspace guarda um MR só; a task pode ter vários):
		// a task vem do título do MR
		n := notas.Note{MR: t, Service: t[:strings.Index(t, "!")]}
		n.Task, _ = a.mrTask(t)
		return n, nil
	}
	return notas.Note{}, err
}

// mrTask acha a task no título do MR pela referência curta
// ("backoffice!2370"). A referência não diz o grupo: ele vem do remoto do
// repo em sources_dir (upstream do fork, senão origin).
func (a *wsAPI) mrTask(ref string) (string, error) {
	repo, n, _ := strings.Cut(ref, "!")
	iid, err := strconv.Atoi(n)
	if err != nil {
		return "", fmt.Errorf("referência de MR inválida: %q", ref)
	}
	remote, err := worktree.UpstreamURL(filepath.Join(a.cfg.Claude.SourcesDir, repo))
	project := gitlab.ProjectPath(remote)
	if err != nil || project == "" {
		return "", fmt.Errorf("%s: sem o repo %s em %s para saber o projeto", ref, repo, a.cfg.Claude.SourcesDir)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return gitlab.New(a.cfg.GitLab.URL, a.cfg.GitLab.Token).JiraKeyOfMR(ctx, project, iid)
}

func noteKey(n notas.Note) string {
	if n.Task != "" {
		return n.Task
	}
	return n.MR
}

func (a *wsAPI) note(target, text, kind string, replaces int64) (string, error) {
	n, err := a.noteTarget(target)
	if err != nil {
		return "", err
	}
	n.Text, n.Kind, n.Replaces = text, kind, replaces
	id, err := notas.Append(a.store.Dir(), n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("nota #%d gravada em %s", id, noteKey(n)), nil
}

func (a *wsAPI) notes(target string, all bool) (string, error) {
	n, err := a.noteTarget(target)
	if err != nil {
		return "", err
	}
	key := noteKey(n)
	if out := notas.Read(a.store.Dir(), key, all); out != "" {
		return out, nil
	}
	return "nenhuma anotação para " + key, nil
}

func (a *wsAPI) search(q notas.Query) (string, error) {
	hits, dropped, err := notas.Search(a.store.Dir(), q)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if len(dropped) > 0 {
		fmt.Fprintf(&b, "(termos com menos de 3 caracteres ignorados: %s)\n", strings.Join(dropped, " "))
	}
	if len(hits) == 0 {
		b.WriteString("nenhuma anotação encontrada")
	}
	for _, h := range hits {
		b.WriteString(notas.HitLine(h) + "\n")
	}
	return strings.TrimSpace(b.String()), nil
}

// migrateNotes importa as notas do formato antigo. A task de um arquivo
// gravado pelo MR vem da sessão que o wmonit ainda guarda ou, sem ela, do
// título do MR no GitLab. Repetir só importa o que faltou.
func (a *wsAPI) migrateNotes() (string, error) {
	tasks, services := map[string]string{}, map[string]string{}
	for _, s := range a.store.Sessions {
		n := notas.FromSession(s)
		if n.Task != "" && n.MR != "" {
			tasks[n.MR] = n.Task
		}
		if n.Task != "" && n.Service != "" {
			services[n.Task] = n.Service
		}
	}
	var unresolved []string
	task := func(mr string) string {
		if t, ok := tasks[mr]; ok {
			return t
		}
		t, err := a.mrTask(mr)
		if err != nil {
			unresolved = append(unresolved, err.Error())
		}
		tasks[mr] = t
		return t
	}
	imported, skipped, err := notas.Migrate(a.store.Dir(), task, func(t string) string { return services[t] })
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf("%d nota(s) importada(s), %d já existiam", imported, skipped)
	if len(unresolved) > 0 {
		out += "\nsem task (ficam no MR até a ligação aparecer):\n- " + strings.Join(unresolved, "\n- ")
	}
	return out, nil
}

func (a *wsAPI) open(target string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", errors.New("informe a chave do Jira, o link da issue ou o link do MR")
	}
	return plugin.OpenLink(a.cfg, a.hc, target)
}

// create pede ao wmonit aberto o workspace de uma issue/MR, como o
// formulário de criação: worktree, branch, workspace do herdr e o Claude com
// a tarefa. Sem o wmonit aberto recusa — só ele grava a sessão.
func (a *wsAPI) create(o wsctl.Order) (string, error) {
	if strings.TrimSpace(o.Target) == "" {
		return "", errors.New("informe a chave do Jira, o link da issue ou o link do MR")
	}
	o.Action = wsctl.ActCreate
	a.progress(fmt.Sprintf("create %s: pedido entregue ao wmonit, aguardando…", o.Target))
	r, err := a.send(o, wsRemoveTotal)
	if errors.Is(err, wsctl.ErrNoHub) {
		return "", fmt.Errorf("%w — abra o wmonit e repita (só ele grava a sessão)", err)
	}
	return r, err
}

// order entrega sleep/remove/ship ao wmonit aberto. Sem wmonit, o sleep fecha
// o workspace direto no herdr (não grava sessão); os outros recusam, porque
// só o wmonit grava a sessão sem ter a gravação desfeita.
func (a *wsAPI) order(target, action string, discard bool) (string, error) {
	s, err := a.resolve(target)
	if err != nil {
		return "", err
	}
	w, open := openWorkspace(a.workspaces(), s)
	if action == wsctl.ActSleep && !open {
		return "", fmt.Errorf("%s já está adormecido", s.Name())
	}
	if action == wsctl.ActRemove && !discard && s.OwnsWorktree() {
		if dirty, err := worktree.HasChanges(s.Worktree); err == nil && dirty {
			return "", fmt.Errorf("%s tem mudanças não commitadas — repita com --discard para descartá-las", s.Worktree)
		}
	}
	if action == wsctl.ActArchive && s.OwnsWorktree() {
		if dirty, err := worktree.HasChanges(s.Worktree); err == nil && dirty {
			return "", fmt.Errorf("%s tem mudanças não commitadas — commite antes de arquivar", s.Worktree)
		}
	}
	// Avisa antes de esperar: pedido sobre o próprio workspace fecha este
	// terminal no meio da espera.
	a.progress(fmt.Sprintf("%s %s: pedido entregue ao wmonit, aguardando…", action, s.Name()))
	total := wsSleepTotal
	if action != wsctl.ActSleep {
		total = wsRemoveTotal
	}
	r, err := a.send(wsctl.Order{Action: action, Session: s.ID, Discard: discard}, total)
	if errors.Is(err, wsctl.ErrNoHub) {
		if action != wsctl.ActSleep {
			return "", fmt.Errorf("%w — abra o wmonit e repita (só ele grava a sessão)", err)
		}
		if err := a.hc.CloseWorkspace(w.ID); err != nil {
			return "", err
		}
		return s.Name() + " adormecido direto no herdr (o wmonit está fechado)", nil
	}
	return r, err
}

// sendPrompt entrega um pedido ao Claude de outro workspace pelo wmonit
// aberto: vai para a fila da sessão e sai quando o agent fica livre; o
// adormecido reabre com o pedido.
func (a *wsAPI) sendPrompt(target, action, text string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", errors.New("informe o workspace de destino")
	}
	if strings.TrimSpace(text) == "" && strings.TrimSpace(action) == "" {
		return "", errors.New("pedido vazio: informe a ação ou o texto")
	}
	s, err := a.resolve(target)
	if err != nil {
		if f, ferr := wsctl.Find(a.store.Sessions, target); ferr == nil && f.Archived() {
			return "", fmt.Errorf("%s está arquivado — restaure com wmonit_open antes", f.Name())
		}
		return "", err
	}
	a.progress(fmt.Sprintf("send %s: pedido entregue ao wmonit, aguardando…", s.Name()))
	r, err := a.send(wsctl.Order{Action: wsctl.ActSend, Session: s.ID, Skill: action, Text: text}, wsRemoveTotal)
	if errors.Is(err, wsctl.ErrNoHub) {
		return "", fmt.Errorf("%w — abra o wmonit e repita (só ele grava a sessão)", err)
	}
	return r, err
}

// send sobe o servidor do wmonit se preciso: é ele quem executa o pedido.
func (a *wsAPI) send(o wsctl.Order, total time.Duration) (string, error) {
	if err := attach.Ensure(a.store.Dir()); err != nil {
		return "", err
	}
	return wsctl.Send(a.store.Dir(), o, wsPickup, total)
}

// event registra o que o hook do Claude Code avisou. Só vale para o Claude
// rodando no workspace do herdr de uma tarefa do wmonit.
func (a *wsAPI) event(kind string, r io.Reader) {
	var in struct {
		Message          string `json:"message"`
		NotificationType string `json:"notification_type"`
		TranscriptPath   string `json:"transcript_path"`
		LastMessage      string `json:"last_assistant_message"`
	}
	_ = json.NewDecoder(r).Decode(&in)
	if a.wsID == "" {
		return
	}
	s, ok := a.store.ByWorkspace(a.wsID)
	if !ok || !s.Active() {
		return
	}
	dir := atencao.Dir(a.store.Dir())
	switch kind {
	case "prompt":
		atencao.Clear(dir, s.ID)
	case "stop":
		atencao.Clear(dir, s.ID, atencao.KindPedido)
		text := in.LastMessage
		if text == "" {
			text = claude.LastText(in.TranscriptPath)
		}
		_ = atencao.Put(dir, atencao.Entry{Session: s.ID, Kind: atencao.KindFim, Text: atencao.Line(text, 160), At: time.Now()})
	case "notify":
		// idle_prompt repete o fim de vez que o stop já registrou
		if in.NotificationType == "idle_prompt" || strings.TrimSpace(in.Message) == "" {
			return
		}
		_ = atencao.Put(dir, atencao.Entry{Session: s.ID, Kind: atencao.KindPedido, Text: atencao.Line(in.Message, 160), At: time.Now()})
	}
}

func formatInfo(in wsInfo) string {
	var b strings.Builder
	b.WriteString(in.Name + " — " + in.Title + "\n")
	b.WriteString("  modo      " + strings.Join(nonEmpty(in.Mode, in.Service, in.Branch), " · ") + "\n")
	b.WriteString("  pasta     " + in.Worktree + "\n")
	if in.Issue != "" {
		b.WriteString("  Jira      " + strings.Join(nonEmpty(in.Issue, paren(in.JiraStatus), in.IssueURL), " ") + "\n")
	}
	if in.MR != "" {
		b.WriteString("  MR        " + strings.Join(nonEmpty(in.MR, paren(in.MRStatus), in.MRURL), " ") + "\n")
	}
	b.WriteString("  git       " + strconv.Itoa(in.Commits) + " commit(s) na branch · " + strconv.Itoa(in.Dirty) + " arquivo(s) não commitado(s)\n")
	if in.Open {
		b.WriteString("  workspace aberto no herdr")
	} else {
		b.WriteString("  workspace fechado (adormecido)")
	}
	return b.String()
}

func formatList(list []wsInfo) string {
	if len(list) == 0 {
		return "nenhum workspace ativo no wmonit"
	}
	var b strings.Builder
	for i, in := range list {
		if i > 0 {
			b.WriteString("\n")
		}
		state := in.Agent
		if !in.Open {
			state = "adormecido"
		}
		b.WriteString(strings.Join(nonEmpty(in.Name, paren(state), in.Title), " "))
		if refs := strings.Join(nonEmpty(in.Issue, paren(in.JiraStatus), in.MR, paren(in.MRStatus)), " "); refs != "" {
			b.WriteString("\n    " + refs)
		}
		if in.Waiting != "" {
			b.WriteString("\n    ⏳ " + in.Waiting)
		}
	}
	return b.String()
}

func nonEmpty(vs ...string) []string {
	var out []string
	for _, v := range vs {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func paren(s string) string {
	if s == "" {
		return ""
	}
	return "(" + s + ")"
}

// todayCommand atende `wmonit today`: o retrato do GitLab/Jira gravado pelo
// wmonit aberto, mais as tarefas manuais pendentes.
func todayCommand(args []string) {
	out, err := todayText(len(args) > 0 && args[0] == "--json")
	if err != nil {
		die(err)
	}
	fmt.Println(out)
}

func todayText(asJSON bool) (string, error) {
	snap, err := hoje.Load(paths.DataDir())
	if err != nil {
		return "", err
	}
	pending, err := pendingTasks()
	if err != nil {
		return "", err
	}
	if asJSON {
		data, err := json.Marshal(struct {
			hoje.Snapshot
			Tasks []tasks.Task `json:"tasks"`
		}{snap, pending})
		return string(data), err
	}
	if snap.At.IsZero() {
		return "", errors.New("o wmonit ainda não gravou o retrato do dia — abra o wmonit")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Retrato de %s\n", snap.At.Format("02/01 15:04"))
	section := func(title string, n int) {
		fmt.Fprintf(&b, "\n%s (%d)\n", title, n)
	}
	section("Reviews aguardando você", len(snap.ReviewPending))
	for _, m := range snap.ReviewPending {
		fmt.Fprintf(&b, "  %s %s%s · atualizado %s · %s\n", m.Ref, m.Title, prefixed(" #", m.Jira), m.Updated.Local().Format("02/01 15:04"), m.URL)
	}
	section("Meus MRs abertos", len(snap.MyOpenMRs))
	for _, m := range snap.MyOpenMRs {
		fmt.Fprintf(&b, "  %s %s%s%s\n", m.Ref, m.Title, prefixed(" #", m.Jira), prefixed(" — ", m.Status))
	}
	section("Issues em andamento", len(snap.InProgress))
	for _, is := range snap.InProgress {
		fmt.Fprintf(&b, "  %s [%s] %s%s%s\n", is.Key, is.Status, is.Summary, prefixed(" · prioridade ", is.Priority), prefixed(" · vence ", is.Due))
	}
	section("Outras issues atribuídas", len(snap.OtherIssues))
	for _, is := range snap.OtherIssues {
		fmt.Fprintf(&b, "  %s [%s] %s%s\n", is.Key, is.Status, is.Summary, prefixed(" · vence ", is.Due))
	}
	section("Tarefas pendentes", len(pending))
	for _, t := range pending {
		fmt.Fprintf(&b, "  %s\n", taskLine(t))
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// wsPending é o que ainda não tem workspace: reviews, MRs meus e issues,
// do retrato que o wmonit grava a cada atualização (hoje.json).
type wsPending struct {
	At    time.Time     `json:"at"`
	Items []pendingItem `json:"items"`
}

type pendingItem struct {
	Kind   string `json:"kind"` // review | mr | issue
	Ref    string `json:"ref"`  // svc!12 ou ROT-123
	Title  string `json:"title"`
	Status string `json:"status,omitempty"`
	Jira   string `json:"jira,omitempty"`
	URL    string `json:"url"`
}

// pending tira do retrato do dia o que já tem tarefa no wmonit (ativa,
// adormecida ou arquivada): o MR pelo link ou pela issue dele, a issue pela
// chave.
func (a *wsAPI) pending() (wsPending, error) {
	snap, err := hoje.Load(a.store.Dir())
	if err != nil {
		return wsPending{}, err
	}
	refs := map[string]string{}
	for _, w := range a.workspaces() {
		for _, s := range a.store.Sessions {
			if s.Workspace == w.ID && w.Tokens["wm_mr"] != "" {
				refs[s.ID] = w.Tokens["wm_mr"]
			}
		}
	}
	issueURL := func(key string) string {
		if key == "" || a.cfg.Jira.URL == "" {
			return ""
		}
		return strings.TrimRight(a.cfg.Jira.URL, "/") + "/browse/" + key
	}
	covered := func(urls ...string) bool {
		for _, u := range urls {
			if u == "" {
				continue
			}
			if _, ok := wsctl.ForURL(a.store.Sessions, u, refs); ok {
				return true
			}
		}
		return false
	}
	out := wsPending{At: snap.At}
	seen := map[string]bool{}
	addMR := func(kind string, m hoje.MR) {
		if seen[m.URL] || covered(m.URL, issueURL(m.Jira)) {
			return
		}
		seen[m.URL] = true
		out.Items = append(out.Items, pendingItem{Kind: kind, Ref: m.Ref, Title: m.Title, Status: m.Status, Jira: m.Jira, URL: m.URL})
	}
	for _, m := range snap.ReviewPending {
		addMR("review", m)
	}
	for _, m := range snap.MyOpenMRs {
		addMR("mr", m)
	}
	issues := append(append([]hoje.Issue{}, snap.InProgress...), snap.OtherIssues...)
	if len(a.cfg.Jira.CodeStatuses) > 0 {
		// só o que pede código, na ordem da config
		var kept []hoje.Issue
		for _, is := range issues {
			if _, ok := statusRank(a.cfg.Jira.CodeStatuses, is.Status); ok {
				kept = append(kept, is)
			}
		}
		sort.SliceStable(kept, func(i, j int) bool {
			ri, _ := statusRank(a.cfg.Jira.CodeStatuses, kept[i].Status)
			rj, _ := statusRank(a.cfg.Jira.CodeStatuses, kept[j].Status)
			return ri < rj
		})
		issues = kept
	}
	for _, is := range issues {
		u := is.URL
		if u == "" {
			u = issueURL(is.Key)
		}
		if seen[is.Key] || covered(u) {
			continue
		}
		seen[is.Key] = true
		out.Items = append(out.Items, pendingItem{Kind: "issue", Ref: is.Key, Title: is.Summary, Status: is.Status, URL: u})
	}
	return out, nil
}

var foldAccents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c")

func foldStatus(s string) string {
	return foldAccents.Replace(strings.ToLower(strings.Join(strings.Fields(s), " ")))
}

// statusRank diz a posição do status na lista: igual, ou o nome da lista
// seguido de um complemento ("Revisão" pega "Revisão 1"), sem acento nem
// maiúscula.
func statusRank(list []string, status string) (int, bool) {
	s := foldStatus(status)
	for i, want := range list {
		w := foldStatus(want)
		if w != "" && (s == w || strings.HasPrefix(s, w+" ")) {
			return i, true
		}
	}
	return 0, false
}

func formatPending(p wsPending) string {
	if len(p.Items) == 0 {
		return "nada sem workspace"
	}
	var b strings.Builder
	for _, it := range p.Items {
		fmt.Fprintf(&b, "%-6s %-14s %s%s\n", it.Kind, it.Ref, it.Title, prefixed(" · ", it.Status))
	}
	return strings.TrimRight(b.String(), "\n")
}

func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

func pendingTasks() ([]tasks.Task, error) {
	store, err := tasks.Load()
	if err != nil {
		return nil, err
	}
	var out []tasks.Task
	for _, t := range store.Tasks {
		if !t.Done {
			out = append(out, t)
		}
	}
	return out, nil
}

func taskLine(t tasks.Task) string {
	return t.Text + prefixed(" · vence ", strings.TrimSpace(t.Due+" "+t.DueTime)) + prefixed(" · ", t.WeekdayLabel()) + prefixed(" · !", t.Priority)
}

// tasksCommand atende `wmonit tasks`: lista as pendentes, adiciona ou conclui
// (essas duas via wmonit aberto, dono do tasks.json).
func tasksCommand(cfg config.Config, args []string) {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
	}
	text := strings.Join(args[min(1, len(args)):], " ")
	var out string
	var err error
	switch sub {
	case "list":
		out, err = tasksText()
	case "add", "done":
		out, err = taskOrder(cfg, sub, text)
	default:
		err = errors.New(`uso: wmonit tasks [list | add "texto @today 15:00 !alta" | done "trecho do texto"]`)
	}
	if err != nil {
		die(err)
	}
	fmt.Println(out)
}

func tasksText() (string, error) {
	pending, err := pendingTasks()
	if err != nil {
		return "", err
	}
	if len(pending) == 0 {
		return "nenhuma tarefa pendente", nil
	}
	lines := make([]string, len(pending))
	for i, t := range pending {
		lines[i] = "- " + taskLine(t)
	}
	return strings.Join(lines, "\n"), nil
}

func taskOrder(cfg config.Config, sub, text string) (string, error) {
	api, err := newWSAPI(cfg)
	if err != nil {
		return "", err
	}
	action := wsctl.ActTaskAdd
	if sub == "done" {
		action = wsctl.ActTaskDone
	}
	out, err := api.send(wsctl.Order{Action: action, Text: text}, wsTaskTotal)
	if errors.Is(err, wsctl.ErrNoHub) {
		return "", fmt.Errorf("%w — abra o wmonit e repita (só ele grava as tarefas)", err)
	}
	return out, err
}
