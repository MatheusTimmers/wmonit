// Package wsctl é o canal de fora para dentro do wmonit: o comando
// `wmonit ws` (chamado de um workspace do herdr) deixa um pedido numa pasta e
// o wmonit aberto o executa. Assim o wmonit continua o único a gravar
// sessions.json — uma gravação de fora seria desfeita pela próxima dele.
package wsctl

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/session"
)

const (
	ActSleep    = "sleep"
	ActRemove   = "remove"
	ActArchive  = "archive"
	ActShip     = "ship"
	ActTaskAdd  = "task-add"
	ActTaskDone = "task-done"
	ActCreate   = "create"
	ActReopen   = "reopen"
	ActSend     = "send"

	orderExt = ".order"
	doneExt  = ".done"
)

// ErrNoHub diz que nenhum wmonit aberto pegou o pedido.
var ErrNoHub = errors.New("o wmonit não está aberto")

type Order struct {
	ID      string `json:"id"`
	Action  string `json:"action"`
	Session string `json:"session"`
	Discard bool   `json:"discard,omitempty"`
	Text    string `json:"text,omitempty"`
	// Skill é a ação pronta do menu do Claude (send); o wmonit monta o texto.
	Skill string `json:"skill,omitempty"`
	// Pedido de criação: a issue/MR (chave ou link), o repo, o modo e se a
	// tarefa já vai para o Claude.
	Target string    `json:"target,omitempty"`
	Repo   string    `json:"repo,omitempty"`
	Mode   string    `json:"mode,omitempty"`
	NoSend bool      `json:"no_send,omitempty"`
	Asked  time.Time `json:"asked"`
}

type Result struct {
	Info string `json:"info,omitempty"`
	Err  string `json:"err,omitempty"`
}

func Dir(dataDir string) string { return filepath.Join(dataDir, "pedidos-ws") }

// Put grava o pedido de forma atômica: o wmonit nunca lê um arquivo pela
// metade.
func Put(dir string, o Order) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, o.ID+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, o.ID+orderExt))
}

// Take lê e apaga os pedidos da pasta. Pedido mais velho que maxAge é
// descartado: quem pediu já desistiu e um remove atrasado surpreenderia.
func Take(dir string, maxAge time.Duration) []Order {
	// Resposta que ninguém leu: quem pediu fechou o próprio workspace.
	dones, _ := filepath.Glob(filepath.Join(dir, "*"+doneExt))
	for _, name := range dones {
		if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) > time.Minute {
			os.Remove(name)
		}
	}
	names, _ := filepath.Glob(filepath.Join(dir, "*"+orderExt))
	sort.Strings(names)
	var out []Order
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil || os.Remove(name) != nil {
			continue
		}
		var o Order
		if json.Unmarshal(data, &o) != nil || time.Since(o.Asked) > maxAge {
			continue
		}
		out = append(out, o)
	}
	return out
}

func Done(dir, id string, r Result) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, id+doneExt), data, 0o644)
}

// Wait espera o wmonit pegar o pedido (até pickup) e responder (até total).
// Pedido não pego é retirado da pasta e volta ErrNoHub.
func Wait(dir, id string, pickup, total time.Duration) (Result, error) {
	order := filepath.Join(dir, id+orderExt)
	done := filepath.Join(dir, id+doneExt)
	start := time.Now()
	for {
		if data, err := os.ReadFile(done); err == nil {
			os.Remove(done)
			var r Result
			if err := json.Unmarshal(data, &r); err != nil {
				return Result{}, err
			}
			return r, nil
		}
		_, err := os.Stat(order)
		taken := os.IsNotExist(err)
		if !taken && time.Since(start) > pickup {
			if os.Remove(order) == nil {
				return Result{}, ErrNoHub
			}
			// sumiu entre o Stat e o Remove: o wmonit acabou de pegar
		}
		if time.Since(start) > total {
			return Result{}, fmt.Errorf("o wmonit pegou o pedido mas não respondeu em %s — confira na tela dele", total)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Resolve acha a sessão ativa do pedido: pelo alvo (id, label, chave, issue
// ou MR), senão pelo workspace do herdr de onde se chama, senão pela pasta.
func Resolve(sessions []session.Session, target, workspaceID, cwd string) (session.Session, error) {
	var active []session.Session
	for _, s := range sessions {
		if s.Active() {
			active = append(active, s)
		}
	}
	if target != "" {
		return byTarget(active, target, "ativo ")
	}
	if workspaceID != "" {
		for _, s := range active {
			if s.Workspace == workspaceID {
				return s, nil
			}
		}
	}
	if cwd != "" {
		// a pasta mais funda vence: um worktree dentro da pasta do repo
		var best session.Session
		bestLen := 0
		for _, s := range active {
			dir := s.Worktree
			if dir == "" {
				dir = s.Repo
			}
			if dir != "" && Within(cwd, dir) && len(dir) > bestLen {
				best, bestLen = s, len(dir)
			}
		}
		if bestLen > 0 {
			return best, nil
		}
	}
	return session.Session{}, errors.New("este terminal não é de um workspace do wmonit — passe o nome do workspace")
}

// Find acha pelo alvo a tarefa que o wmonit ainda guarda — ativa, adormecida
// ou arquivada —, para levar o usuário até ela.
func Find(sessions []session.Session, target string) (session.Session, error) {
	var kept []session.Session
	for _, s := range sessions {
		if reopenable(s) {
			kept = append(kept, s)
		}
	}
	return byTarget(kept, target, "")
}

func reopenable(s session.Session) bool { return s.Active() || s.Archived() }

func byTarget(sessions []session.Session, target, kind string) (session.Session, error) {
	var hits []session.Session
	for _, s := range sessions {
		for _, v := range []string{s.ID, s.Label, s.Key, s.Issue, s.MRRef()} {
			if v != "" && strings.EqualFold(v, target) {
				hits = append(hits, s)
				break
			}
		}
	}
	switch len(hits) {
	case 0:
		return session.Session{}, fmt.Errorf("nenhum workspace %sdo wmonit para %q", kind, target)
	case 1:
		return hits[0], nil
	}
	var names []string
	for _, s := range hits {
		names = append(names, s.Name())
	}
	return session.Session{}, fmt.Errorf("%q bate com %d workspaces (%s) — use o nome do workspace", target, len(hits), strings.Join(names, ", "))
}

// Send entrega o pedido ao wmonit aberto e devolve a resposta dele.
func Send(dataDir string, o Order, pickup, total time.Duration) (string, error) {
	dir := Dir(dataDir)
	o.ID = strconv.FormatInt(time.Now().UnixNano(), 10)
	o.Asked = time.Now()
	if err := Put(dir, o); err != nil {
		return "", err
	}
	r, err := Wait(dir, o.ID, pickup, total)
	if err != nil {
		return "", err
	}
	if r.Err != "" {
		return "", errors.New(r.Err)
	}
	return r.Info, nil
}

var browseKey = regexp.MustCompile(`/browse/([A-Z][A-Z0-9]*-\d+)`)

// ForURL acha a tarefa (ativa, adormecida ou arquivada) que já cuida da issue
// do Jira ou do MR do link.
// mrRefs traz o MR que o wmonit achou para cada sessão (token wm_mr do
// workspace), porque a sessão de issue não guarda o MR que nasceu depois.
func ForURL(sessions []session.Session, link string, mrRefs map[string]string) (session.Session, bool) {
	link = strings.TrimRight(link, "/")
	var key, ref string
	if proj, iid, ok := gitlab.MRFromURL(link); ok {
		ref = path.Base(proj) + "!" + strconv.Itoa(iid)
	} else if m := browseKey.FindStringSubmatch(link); m != nil {
		key = m[1]
	} else {
		return session.Session{}, false
	}
	for _, s := range sessions {
		if !reopenable(s) {
			continue
		}
		switch {
		case s.URL != "" && strings.EqualFold(strings.TrimRight(s.URL, "/"), link),
			key != "" && (strings.EqualFold(s.IssueKey(), key) || strings.EqualFold(s.Key, key)),
			ref != "" && (strings.EqualFold(s.MRRef(), ref) || strings.EqualFold(mrRefs[s.ID], ref)):
			return s, true
		}
	}
	return session.Session{}, false
}

// Within diz se path é dir ou fica dentro dele (sem diferenciar maiúsculas).
func Within(path, dir string) bool {
	p := strings.ToLower(filepath.Clean(path))
	d := strings.ToLower(filepath.Clean(dir))
	return p == d || strings.HasPrefix(p, d+string(filepath.Separator))
}
