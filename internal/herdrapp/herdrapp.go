// Package herdrapp liga o wmonit ao Herdr app (a janela, `herdr-app`) e ao
// herdr-core (`hc`), com o mesmo contrato do cliente do herdr TUI: space é o
// workspace, terminal é o pane e terminal com nome é o agent.
package herdrapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/timmers/wmonit/internal/herdr"
	"github.com/timmers/wmonit/internal/store"
)

const (
	timeout = 15 * time.Second
	// Tempo para os terminais de um space fechado saírem: o worktree só
	// pode ser apagado depois.
	closeWait  = 5 * time.Second
	labelSpace = "herdr.space"
	labelTab   = "herdr.tab"
)

type Client struct {
	App  string // herdr-app
	Core string // hc
	// meta guarda os tokens que o wmonit publica por space (o Herdr app não
	// tem metadados de workspace): o `wmonit ws` e o mod da sidebar leem.
	meta store.JSON[Meta]
	mu   sync.Mutex
}

// Meta é o arquivo de tokens: id do space → token → valor.
type Meta struct {
	Spaces map[string]map[string]string `json:"spaces"`
}

// MetaFile é onde fica o arquivo de tokens, na pasta de dados do wmonit.
func MetaFile(dataDir string) string { return filepath.Join(dataDir, "herdr-app-meta.json") }

// New usa os executáveis da config ou, sem eles, o do PATH e por fim o da
// instalação padrão no Windows. dataDir guarda o arquivo de tokens.
func New(app, core, dataDir string) *Client {
	return &Client{App: resolveBin(app, "herdr-app", "herdr-app"), Core: resolveBin(core, "hc", "herdr-core"),
		meta: store.JSON[Meta]{Path: MetaFile(dataDir)}}
}

func resolveBin(bin, name, dir string) string {
	if bin != "" {
		return bin
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		p := filepath.Join(base, "Programs", dir, name+".exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return name
}

func run(bin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	name := filepath.Base(bin) + " " + strings.Join(args[:min(2, len(args))], " ")
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s: sem resposta em %s", name, timeout)
	}
	if err != nil {
		if msg := errorText(stdout.Bytes(), stderr.Bytes()); msg != "" {
			return nil, fmt.Errorf("%s: %s", name, msg)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

// errorText lê o erro nos dois formatos: `{"error": "..."}` do herdr-app e
// `{"error": {"message": ...}}` do hc.
func errorText(outs ...[]byte) string {
	for _, out := range outs {
		var e struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(bytes.TrimSpace(out), &e) != nil || len(e.Error) == 0 {
			continue
		}
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			return s
		}
		var o struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &o) == nil && o.Message != "" {
			return o.Message
		}
	}
	for _, out := range outs {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	return ""
}

// do roda um comando da janela com argumentos em JSON (sem aspas de shell).
func (c *Client) do(out any, command string, args map[string]any) error {
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	res, err := run(c.App, "do", command, string(data))
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res, out)
}

func (c *Client) hc(args ...string) ([]byte, error) { return run(c.Core, args...) }

type lsTerminal struct {
	Terminal string  `json:"terminal"`
	Status   *string `json:"status"`
	App      *string `json:"app"`
	Name     *string `json:"name"`
}

type lsTab struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Active    bool         `json:"active"`
	Terminals []lsTerminal `json:"terminals"`
}

type lsSpace struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Folder string  `json:"folder"`
	Active bool    `json:"active"`
	Tabs   []lsTab `json:"tabs"`
}

func (c *Client) spaces() ([]lsSpace, error) {
	data, err := run(c.App, "ls")
	if err != nil {
		return nil, err
	}
	var r struct {
		Spaces []lsSpace `json:"spaces"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("herdr-app ls: resposta inválida: %w", err)
	}
	return r.Spaces, nil
}

// urgency segue a ordem do Herdr app: blocked > done > working > idle.
var urgency = map[string]int{herdr.StatusBlocked: 4, herdr.StatusDone: 3, herdr.StatusWorking: 2, herdr.StatusIdle: 1}

// status traduz o estado do agent. "error" pede a pessoa, como blocked.
func status(s *string) string {
	if s == nil || *s == "" {
		return herdr.StatusUnknown
	}
	if *s == "error" {
		return herdr.StatusBlocked
	}
	return *s
}

// kind devolve o nome curto do agent ("claude-code" → "claude").
func kind(app string) string {
	if strings.HasPrefix(app, "claude") {
		return "claude"
	}
	return app
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// State monta o retrato no formato do herdr TUI a partir de `herdr-app ls`.
func (c *Client) State() (herdr.State, error) {
	spaces, err := c.spaces()
	if err != nil {
		return herdr.State{}, err
	}
	meta, _ := c.meta.Load()
	var st herdr.State
	for i, sp := range spaces {
		ws := herdr.Workspace{ID: sp.ID, Label: sp.Name, Number: i + 1, Focused: sp.Active, TabCount: len(sp.Tabs), AgentStatus: herdr.StatusUnknown,
			Tokens: meta.Spaces[sp.ID]}
		for j, tb := range sp.Tabs {
			if tb.Active {
				ws.ActiveTabID = tb.ID
			}
			st.Tabs = append(st.Tabs, herdr.Tab{ID: tb.ID, WorkspaceID: sp.ID, Label: tb.Name, Number: j + 1})
			for _, t := range tb.Terminals {
				pane := herdr.Pane{ID: t.Terminal, TabID: tb.ID, WorkspaceID: sp.ID, AgentStatus: status(t.Status)}
				st.Panes = append(st.Panes, pane)
				// Agent é o que reporta status ou o que o wmonit subiu com
				// nome: o Claude só reporta depois do diálogo de confiança.
				if t.App == nil && t.Name == nil {
					continue
				}
				st.Agents = append(st.Agents, herdr.Agent{
					Name: str(t.Name), Kind: kind(str(t.App)), Status: pane.AgentStatus,
					PaneID: t.Terminal, TabID: tb.ID, WorkspaceID: sp.ID,
				})
				if urgency[pane.AgentStatus] > urgency[ws.AgentStatus] {
					ws.AgentStatus = pane.AgentStatus
				}
			}
		}
		st.Workspaces = append(st.Workspaces, ws)
	}
	return st, nil
}

func (c *Client) Workspaces() ([]herdr.Workspace, error) {
	st, err := c.State()
	return st.Workspaces, err
}

func (c *Client) Tabs(workspaceID string) ([]herdr.Tab, error) {
	st, err := c.State()
	var out []herdr.Tab
	for _, t := range st.Tabs {
		if t.WorkspaceID == workspaceID {
			out = append(out, t)
		}
	}
	return out, err
}

// Panes completa a pasta de cada terminal com o `hc ls` (o `herdr-app ls`
// não a traz).
func (c *Client) Panes(workspaceID string) ([]herdr.Pane, error) {
	st, err := c.State()
	if err != nil {
		return nil, err
	}
	cwd := map[string]string{}
	if data, err := c.hc("ls", "--json"); err == nil {
		var r struct {
			Terminals []struct {
				Address string `json:"address"`
				Cwd     string `json:"cwd"`
			} `json:"terminals"`
		}
		if json.Unmarshal(data, &r) == nil {
			for _, t := range r.Terminals {
				cwd[t.Address] = t.Cwd
			}
		}
	}
	var out []herdr.Pane
	for _, p := range st.Panes {
		if p.WorkspaceID == workspaceID {
			p.Cwd = cwd[p.ID]
			out = append(out, p)
		}
	}
	return out, nil
}

// ReportMetadata grava os tokens do space no arquivo (valor vazio apaga) e
// descarta os de spaces que não existem mais.
func (c *Client) ReportMetadata(workspaceID, _ string, tokens map[string]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, _ := c.meta.Load()
	if m.Spaces == nil {
		m.Spaces = map[string]map[string]string{}
	}
	if spaces, err := c.spaces(); err == nil {
		live := map[string]bool{}
		for _, sp := range spaces {
			live[sp.ID] = true
		}
		for id := range m.Spaces {
			if !live[id] {
				delete(m.Spaces, id)
			}
		}
	}
	t := m.Spaces[workspaceID]
	if t == nil {
		t = map[string]string{}
	}
	for k, v := range tokens {
		if v == "" {
			delete(t, k)
		} else {
			t[k] = v
		}
	}
	if len(t) == 0 {
		delete(m.Spaces, workspaceID)
	} else {
		m.Spaces[workspaceID] = t
	}
	return c.meta.Save(m)
}

// Notify não tem comando no Herdr app; os avisos de desktop do wmonit
// continuam saindo pelo próprio wmonit.
func (c *Client) Notify(string, string, string) error { return nil }

type created struct {
	Space    string `json:"space"`
	Tab      string `json:"tab"`
	Terminal string `json:"terminal"`
}

func (c *Client) CreateWorkspace(label, cwd string) (herdr.Workspace, herdr.Tab, herdr.Pane, error) {
	var r created
	if err := c.do(&r, "space.new", map[string]any{"name": label, "folder": cwd, "focus": false}); err != nil {
		return herdr.Workspace{}, herdr.Tab{}, herdr.Pane{}, err
	}
	return herdr.Workspace{ID: r.Space, Label: label},
		herdr.Tab{ID: r.Tab, WorkspaceID: r.Space},
		herdr.Pane{ID: r.Terminal, TabID: r.Tab, WorkspaceID: r.Space, Cwd: cwd}, nil
}

func (c *Client) CreateTab(workspaceID, cwd, label string) (herdr.Tab, herdr.Pane, error) {
	var r created
	if err := c.do(&r, "tab.new", map[string]any{"space": workspaceID, "name": label, "folder": cwd, "focus": false}); err != nil {
		return herdr.Tab{}, herdr.Pane{}, err
	}
	return herdr.Tab{ID: r.Tab, WorkspaceID: workspaceID, Label: label},
		herdr.Pane{ID: r.Terminal, TabID: r.Tab, WorkspaceID: workspaceID, Cwd: cwd}, nil
}

func (c *Client) RenameTab(tabID, label string) error {
	return c.do(nil, "tab.rename", map[string]any{"id": tabID, "name": label})
}

func (c *Client) FocusWorkspace(workspaceID string) error {
	return c.do(nil, "space.select", map[string]any{"id": workspaceID})
}

// CloseWorkspace fecha o space e espera os terminais dele saírem, para o
// worktree poder ser removido logo depois; os terminais encerrados somem do
// `hc ls --all`.
func (c *Client) CloseWorkspace(workspaceID string) error {
	var terms []string
	if spaces, err := c.spaces(); err == nil {
		for _, sp := range spaces {
			if sp.ID != workspaceID {
				continue
			}
			for _, tb := range sp.Tabs {
				for _, t := range tb.Terminals {
					terms = append(terms, t.Terminal)
				}
			}
		}
	}
	if err := c.do(nil, "space.close", map[string]any{"id": workspaceID, "confirmed": true}); err != nil {
		return err
	}
	deadline := time.Now().Add(closeWait)
	for _, t := range terms {
		for c.live(t) && time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
		}
		_, _ = c.hc("rm", t, "--json")
	}
	return nil
}

type terminal struct {
	Pid    int               `json:"pid"`
	State  string            `json:"state"`
	Cwd    string            `json:"cwd"`
	Labels map[string]string `json:"labels"`
}

func (c *Client) get(t string) (terminal, error) {
	data, err := c.hc("get", t, "--json")
	if err != nil {
		return terminal{}, err
	}
	var r terminal
	err = json.Unmarshal(data, &r)
	return r, err
}

func (c *Client) live(t string) bool {
	r, err := c.get(t)
	return err == nil && r.State == "live"
}

// Run digita o comando no shell do terminal e tecla Enter.
func (c *Client) Run(paneID, command string) error {
	_, err := c.hc("send", paneID, command, "--json")
	return err
}

// StartAgent sobe o agent como terminal com nome na mesma aba do terminal
// paneID (o shell que a aba nova trouxe) e encerra esse shell. O nome é o
// que o wmonit usa depois para Prompt, Read e SendKeys.
func (c *Client) StartAgent(name, kind, paneID string, args ...string) error {
	t, err := c.get(paneID)
	if err != nil {
		return err
	}
	space, tab := t.Labels[labelSpace], t.Labels[labelTab]
	if space == "" || tab == "" {
		return errors.New("hc: o terminal " + paneID + " não está numa aba do Herdr app")
	}
	cmd := []string{"run", "--bg", "--json", "--no-parent", "--keep", "--name", name,
		"--label", labelSpace + "=" + space, "--label", labelTab + "=" + tab}
	if t.Cwd != "" {
		cmd = append(cmd, "--cwd", t.Cwd)
	}
	cmd = append(append(cmd, "--", kind), args...)
	if _, err := c.hc(cmd...); err != nil {
		return err
	}
	// O shell só sai depois que a janela pôs o agent na aba: aba vazia
	// fecha, e a recriada perde o nome.
	deadline := time.Now().Add(closeWait)
	for !c.inTab(tab, name) && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	if _, err := c.hc("kill", paneID, "--json"); err == nil {
		deadline := time.Now().Add(closeWait)
		for c.live(paneID) && time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
		}
		_, _ = c.hc("rm", paneID, "--json")
	}
	return nil
}

// inTab diz se o terminal com o nome já aparece na aba.
func (c *Client) inTab(tabID, name string) bool {
	spaces, err := c.spaces()
	if err != nil {
		return false
	}
	for _, sp := range spaces {
		for _, tb := range sp.Tabs {
			if tb.ID != tabID {
				continue
			}
			for _, t := range tb.Terminals {
				if str(t.Name) == name {
					return true
				}
			}
		}
	}
	return false
}

func (c *Client) Prompt(agent, text string) error {
	_, err := c.hc("send", agent, text, "--json")
	return err
}

func (c *Client) SendKeys(agent string, keys ...string) error {
	_, err := c.hc(append(append([]string{"keys", agent}, keys...), "--json")...)
	return err
}

func (c *Client) Read(agent string, lines int) (string, error) {
	data, err := c.hc("read", agent, "--lines", fmt.Sprint(lines))
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(data), "\n "), nil
}

// ReadHint é como o Claude das pendências lê a tela de um agent aqui.
func (c *Client) ReadHint() (string, []string) {
	return "hc read <nome> --lines 120", []string{"Bash(hc read *)", "Bash(hc ls*)"}
}

// FocusProcess vai para a aba cujo terminal roda um dos processos (o
// wmonit aberto e os ancestrais dele: o shell que o terminal criou).
func (c *Client) FocusProcess(pids []int) error {
	data, err := c.hc("ls", "--json")
	if err != nil {
		return err
	}
	var list []struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	want := map[int]bool{}
	for _, p := range pids {
		want[p] = true
	}
	for _, t := range list {
		r, err := c.get(t.Address)
		if err != nil || !want[r.Pid] {
			continue
		}
		if sp := r.Labels["herdr.space"]; sp != "" {
			if err := c.do(nil, "space.select", map[string]any{"id": sp}); err != nil {
				return err
			}
		}
		if tb := r.Labels["herdr.tab"]; tb != "" {
			return c.do(nil, "tab.select", map[string]any{"id": tb})
		}
		return nil
	}
	return errors.New("aba do wmonit não encontrada")
}

// OpenTab abre um programa numa aba nova da janela (o wmonit com --open).
func (c *Client) OpenTab(name string, argv ...string) error {
	return c.do(nil, "terminal.open", map[string]any{"argv": argv, "place": "tab", "name": name})
}
