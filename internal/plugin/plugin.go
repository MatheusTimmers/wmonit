package plugin

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/timmers/wmonit/internal/atencao"
	"github.com/timmers/wmonit/internal/attach"
	"github.com/timmers/wmonit/internal/browser"
	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/herdr"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/paths"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/worktree"
	"github.com/timmers/wmonit/internal/wsctl"
)

const (
	ID       = "wmonit"
	Pane     = "hub"
	OpenEnv  = "WMONIT_OPEN"
	Manifest = "herdr-plugin.toml"
)

func Dir() string { return filepath.Join(paths.DataDir(), "herdr-plugin") }

func ManifestText(exe string, cfg config.Config) string {
	q := func(s string) string { return fmt.Sprintf("%q", s) }
	cmd := func(args ...string) string {
		parts := []string{q(exe)}
		for _, a := range args {
			parts = append(parts, q(a))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `id = %q
name = "wmonit"
version = "0.1.0"
min_herdr_version = "0.9.0"
description = "Hub de tarefas do Jira/GitLab dentro do herdr"
platforms = ["linux", "macos", "windows"]

[[panes]]
id = %q
title = "wmonit"
placement = "popup"
width = "90%%"
height = "90%%"
command = %s

[[actions]]
id = "open"
title = "Abrir o wmonit"
contexts = ["workspace"]
command = %s

[[actions]]
id = "link"
title = "Abrir a tarefa do link no wmonit"
contexts = ["workspace"]
command = %s

[[actions]]
id = "next"
title = "Ir para o próximo workspace que espera você"
contexts = ["workspace"]
command = %s

[[actions]]
id = "sync"
title = "Atualizar a sidebar com Jira/MR/git"
contexts = ["workspace"]
command = %s

[[startup]]
command = %s
`, ID, Pane, cmd(), cmd("herdr-action", "open"), cmd("herdr-action", "link"), cmd("herdr-action", "next"), cmd("herdr-action", "sync"), cmd("herdr-action", "sync"))
	if p := urlPattern(cfg.Jira.URL, `/browse/[A-Z][A-Z0-9]*-[0-9]+`); p != "" {
		fmt.Fprintf(&b, `
[[link_handlers]]
id = "jira-issue"
title = "Criar workspace para a issue"
pattern = %q
action = "link"
`, p)
	}
	if p := urlPattern(cfg.GitLab.URL, `/.+/-/merge_requests/[0-9]+`); p != "" {
		fmt.Fprintf(&b, `
[[link_handlers]]
id = "gitlab-mr"
title = "Criar workspace para o MR"
pattern = %q
action = "link"
`, p)
	}
	return b.String()
}

func urlPattern(base, suffix string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return ""
	}
	return "^" + regexp.QuoteMeta(base) + suffix + "/?$"
}

func herdrBin(cfg config.Config) string {
	if b := os.Getenv("HERDR_BIN_PATH"); b != "" {
		return b
	}
	return cfg.Herdr.Bin
}

func Install(cfg config.Config) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, Manifest), []byte(ManifestText(exe, cfg)), 0o644); err != nil {
		return "", err
	}
	bin := herdrBin(cfg)
	_ = exec.Command(bin, "plugin", "unlink", ID).Run()
	if out, err := exec.Command(bin, "plugin", "link", dir).CombinedOutput(); err != nil {
		return "", fmt.Errorf("herdr plugin link: %s", strings.TrimSpace(string(out)))
	}
	return dir, nil
}

func Uninstall(cfg config.Config) error {
	if out, err := exec.Command(herdrBin(cfg), "plugin", "unlink", ID).CombinedOutput(); err != nil {
		return fmt.Errorf("herdr plugin unlink: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func Action(cfg config.Config, name string) error {
	bin := herdrBin(cfg)
	switch name {
	case "open":
		return openPane(bin, "")
	case "link":
		target := os.Getenv("HERDR_PLUGIN_CLICKED_URL")
		if target == "" {
			return fmt.Errorf("sem HERDR_PLUGIN_CLICKED_URL")
		}
		hc := herdr.New(bin)
		hc.Session = cfg.Herdr.Session
		if s, ok := existingFor(hc, target); ok {
			// Tarefa que já tem workspace: o clique abre o link, não um
			// workspace novo.
			_ = hc.Notify("wmonit", s.Name()+" já tem workspace — abrindo o link", "")
			return browser.Open(target)
		}
		return openPane(bin, target)
	case "next":
		hc := herdr.New(bin)
		hc.Session = cfg.Herdr.Session
		return Next(hc, os.Getenv("HERDR_WORKSPACE_ID"))
	case "sync":
		hc := herdr.New(bin)
		hc.Session = cfg.Herdr.Session
		return Sync(cfg, hc)
	}
	return fmt.Errorf("ação desconhecida: %s", name)
}

// Waiting é um workspace que espera você, do mais urgente para o menos.
type Waiting struct {
	WorkspaceID string
	Label       string
	Session     string // vazio para workspace fora do wmonit
	Rank        int    // 0 Claude pedindo algo, 1 novidade no MR/Jira, 2 terminou e não foi visto
	Text        string
	At          time.Time
}

// Queue junta o que o herdr sabe (agent blocked/done) com os avisos do
// wmonit e dos hooks do Claude. Fim de vez só conta enquanto o herdr ainda
// não marcou como visto (done): depois de olhar, o workspace sai da fila.
func Queue(snap hub.Snapshot, sessions []session.Session, entries []atencao.Entry) []Waiting {
	byWS := map[string]*Waiting{}
	add := func(wsID, label, sess string, rank int, text string, at time.Time) {
		w, ok := byWS[wsID]
		if !ok {
			w = &Waiting{WorkspaceID: wsID, Label: label, Session: sess, Rank: rank, Text: text, At: at}
			byWS[wsID] = w
			return
		}
		if rank < w.Rank || rank == w.Rank && text != "" && w.Text == "" {
			w.Rank, w.Text = rank, text
		}
		if !at.IsZero() && (w.At.IsZero() || at.Before(w.At)) {
			w.At = at
		}
	}
	owner := map[string]session.Session{}
	for _, s := range sessions {
		if s.Active() && s.Workspace != "" {
			owner[s.Workspace] = s
		}
	}
	for _, a := range snap.Agents {
		ws, ok := snap.Workspace(a.WorkspaceID)
		if !ok {
			continue
		}
		s := owner[a.WorkspaceID]
		switch a.Status {
		case herdr.StatusBlocked:
			add(ws.ID, ws.Label, s.ID, 0, "", time.Time{})
		case herdr.StatusDone:
			add(ws.ID, ws.Label, s.ID, 2, "", time.Time{})
		}
	}
	for _, e := range entries {
		var s session.Session
		for _, x := range sessions {
			if x.ID == e.Session && x.Active() && x.Workspace != "" {
				s = x
			}
		}
		ws, ok := snap.Workspace(s.Workspace)
		if !ok {
			continue
		}
		w, queued := byWS[ws.ID]
		switch e.Kind {
		case atencao.KindMR, atencao.KindJira:
			add(ws.ID, ws.Label, s.ID, e.Rank(), e.Text, e.At)
		case atencao.KindPedido, atencao.KindFim:
			// só explica o que o herdr já mostra; não põe na fila sozinho
			if queued && (w.Rank == 0) == (e.Kind == atencao.KindPedido) {
				add(ws.ID, ws.Label, s.ID, w.Rank, e.Text, e.At)
			}
		}
	}
	out := make([]Waiting, 0, len(byWS))
	for _, w := range byWS {
		out = append(out, *w)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rank != out[j].Rank {
			return out[i].Rank < out[j].Rank
		}
		if out[i].At.IsZero() != out[j].At.IsZero() {
			return !out[i].At.IsZero()
		}
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.Before(out[j].At)
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// Next foca o workspace mais urgente da fila, pulando aquele de onde se
// chama — repetir a tecla percorre a fila.
func Next(hc *herdr.Client, current string) error {
	store, err := session.Load()
	if err != nil {
		return err
	}
	snap := hub.Poll(hc)
	if !snap.Online() {
		return snap.Err
	}
	q := Queue(snap, store.Sessions, atencao.List(atencao.Dir(paths.DataDir())))
	for _, w := range q {
		if w.WorkspaceID != current {
			return hc.FocusWorkspace(w.WorkspaceID)
		}
	}
	return hc.Notify("wmonit", "nenhum outro workspace esperando você", "")
}

// Tempo para o wmonit aberto pegar o pedido de reabrir, e para reabrir
// (restaurar um arquivado recria o worktree).
const (
	reopenPickup = 5 * time.Second
	reopenTotal  = 3 * time.Minute
)

// tabOpener abre um programa numa aba nova: o Herdr app, que não tem o
// popup do plugin.
type tabOpener interface {
	OpenTab(name string, argv ...string) error
}

// processFocuser vai para a aba em que um processo roda: o Herdr app.
type processFocuser interface {
	FocusProcess(pids []int) error
}

// OpenLink leva à tarefa: foca o workspace que já cuida dela, reabre a
// adormecida ou arquivada (como o a do wmonit), senão abre o wmonit com a
// criação do workspace preenchida (você confirma lá) — no popup do plugin,
// no herdr TUI, ou numa aba, no Herdr app.
func OpenLink(cfg config.Config, hc hub.Backend, target string) (string, error) {
	s, ok := existingFor(hc, target)
	if !ok {
		if store, err := session.Load(); err == nil {
			if hit, err := wsctl.Find(store.Sessions, target); err == nil {
				s, ok = hit, true
			}
		}
	}
	if ok {
		if ws, found := hub.Poll(hc).WorkspaceByLabel(s.Label); found {
			if err := hc.FocusWorkspace(ws.ID); err != nil {
				return "", err
			}
			return s.Name() + " já tem workspace — focado no herdr", nil
		}
		if err := attach.Ensure(paths.DataDir()); err != nil {
			return "", err
		}
		info, err := wsctl.Send(paths.DataDir(), wsctl.Order{Action: wsctl.ActReopen, Session: s.ID}, reopenPickup, reopenTotal)
		if errors.Is(err, wsctl.ErrNoHub) {
			return "", fmt.Errorf("%w — abra o wmonit e repita (só ele reabre a tarefa)", err)
		}
		return info, err
	}
	// O wmonit já aberto num terminal recebe o pedido ali mesmo: abrir outro
	// desconectaria aquele.
	if pids, ok, err := attach.OpenInTerminal(paths.DataDir(), target); err != nil {
		return "", err
	} else if ok {
		if f, ok := hc.(processFocuser); ok {
			_ = f.FocusProcess(pids)
		}
		return "criação do workspace aberta no wmonit já aberto — confirme lá", nil
	}
	if t, ok := hc.(tabOpener); ok {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		if err := t.OpenTab("wmonit", exe, "--open", target); err != nil {
			return "", err
		}
		return "criação do workspace aberta numa aba do wmonit — confirme lá", nil
	}
	if err := openPane(herdrBin(cfg), target); err != nil {
		return "", err
	}
	return "criação do workspace aberta no popup do wmonit — confirme lá", nil
}

func existingFor(hc interface {
	Workspaces() ([]herdr.Workspace, error)
}, link string) (session.Session, bool) {
	store, err := session.Load()
	if err != nil {
		return session.Session{}, false
	}
	refs := map[string]string{}
	if list, err := hc.Workspaces(); err == nil {
		for _, s := range store.Sessions {
			for _, w := range list {
				if w.ID == s.Workspace && w.Tokens["wm_mr"] != "" {
					refs[s.ID] = w.Tokens["wm_mr"]
				}
			}
		}
	}
	return wsctl.ForURL(store.Sessions, link, refs)
}

func openPane(bin, target string) error {
	args := []string{"plugin", "pane", "open", "--plugin", ID, "--entrypoint", Pane}
	if target != "" {
		args = append(args, "--env", OpenEnv+"="+target)
	}
	if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("herdr plugin pane open: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func Sync(cfg config.Config, h *herdr.Client) error {
	store, err := session.Load()
	if err != nil {
		return err
	}
	snap := hub.Poll(h)
	if !snap.Online() {
		return snap.Err
	}
	for i := range store.Sessions {
		s := &store.Sessions[i]
		hub.Reconcile(s, snap)
		if !s.Active() || s.Workspace == "" {
			continue
		}
		ws, ok := snap.Workspace(s.Workspace)
		if !ok {
			continue
		}
		in := hub.MetaInput{Session: *s}
		if info, err := worktree.Inspect(hub.Dir(*s)); err == nil {
			in.Git = &info
		}
		if diff := hub.TokensChanged(hub.CurrentTokens(ws.Tokens), hub.Tokens(in)); len(diff) > 0 {
			if err := h.ReportMetadata(ws.ID, hub.MetaSource, diff); err != nil {
				return err
			}
		}
	}
	return store.Save()
}
