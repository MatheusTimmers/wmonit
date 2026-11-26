package main

import (
	"flag"
	"fmt"
	"os"

	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/timmers/wmonit/internal/attach"
	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/demo"
	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/herdr"
	"github.com/timmers/wmonit/internal/herdrapp"
	"github.com/timmers/wmonit/internal/history"
	"github.com/timmers/wmonit/internal/hub"
	"github.com/timmers/wmonit/internal/jira"
	"github.com/timmers/wmonit/internal/paths"
	"github.com/timmers/wmonit/internal/plugin"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/tasks"
	"github.com/timmers/wmonit/internal/ui"
)

func main() {
	demoMode := flag.Bool("demo", false, "roda com dados fictícios, sem tocar na config/dados reais")
	open := flag.String("open", os.Getenv(plugin.OpenEnv), "abre direto a criação de workspace para uma issue/MR (chave, link do Jira ou do MR)")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		die(err)
	}

	switch flag.Arg(0) {
	case "herdr-plugin":
		herdrPlugin(cfg, flag.Arg(1))
		return
	case "herdr-action":
		if err := plugin.Action(cfg, flag.Arg(1)); err != nil {
			die(err)
		}
		return
	case "ws":
		wsCommand(cfg, flag.Args()[1:])
		return
	case "today":
		todayCommand(flag.Args()[1:])
		return
	case "tasks":
		tasksCommand(cfg, flag.Args()[1:])
		return
	case "mcp":
		mcpCommand(cfg)
		return
	case "serve":
		serve(cfg)
		return
	case "server":
		serverCommand(flag.Arg(1))
		return
	case "":
	default:
		die(fmt.Errorf("comando desconhecido %q (use herdr-plugin, ws, today, tasks, mcp ou server)", flag.Arg(0)))
	}

	if !*demoMode {
		// A TUI roda no servidor em segundo plano; este terminal só se
		// conecta a ele.
		warn, err := attach.Attach(paths.DataDir(), *open)
		if err != nil {
			die(err)
		}
		if warn != "" {
			// ao sair da tela alternativa o cursor volta para onde estava,
			// no meio da linha: \r leva para o começo
			fmt.Println("\rwmonit:", warn)
		}
		return
	}

	// O demo roda neste terminal, com dados fictícios numa pasta por
	// execução (um caminho fixo colidiria entre usuários da mesma máquina).
	dir, err := os.MkdirTemp("", "wmonit-demo-")
	if err != nil {
		die(err)
	}
	demo.SeedData(dir)
	m := newModel(cfg, dir, true).WithOpen(*open)
	if _, err := tea.NewProgram(m).Run(); err != nil {
		die(err)
	}
}

// newModel é o composition root: o demo troca as fontes de dados por dados
// fictícios, sem tocar nos dados reais.
func newModel(cfg config.Config, dir string, demoMode bool) ui.Model {
	store, err := tasks.LoadFrom(dir)
	if err != nil {
		die(err)
	}
	hist, _ := history.LoadFrom(dir)
	sess, _ := session.LoadFrom(dir)
	if demoMode {
		return ui.New(cfg, store, hist, sess, demo.GitLabSource{}, demo.JiraSource{}, demo.NewHerdr(), "🧪 DEMO")
	}
	gl := gitlab.New(cfg.GitLab.URL, cfg.GitLab.Token)
	ji := jira.New(cfg.Jira.URL, cfg.Jira.Auth, cfg.Jira.Email, cfg.Jira.Token, cfg.Jira.ComplexityField)
	return ui.New(cfg, store, hist, sess, gl, ji, newHerdr(cfg), "")
}

// newHerdr devolve o herdr escolhido em [herdr] backend: o TUI (padrão) ou
// o Herdr app.
func newHerdr(cfg config.Config) hub.Backend {
	if cfg.Herdr.App() {
		return herdrapp.New(cfg.Herdr.AppBin, cfg.Herdr.CoreBin, paths.DataDir())
	}
	hc := herdr.New(cfg.Herdr.Bin)
	hc.Session = cfg.Herdr.Session
	return hc
}

// serve roda o servidor: a TUI sem terminal próprio, à espera de que um
// `wmonit` se conecte. O pipe é reservado antes de carregar os dados, para
// um segundo servidor desistir logo.
func serve(cfg config.Config) {
	dir := paths.DataDir()
	srv, err := attach.Listen(dir)
	if err != nil {
		die(fmt.Errorf("o servidor do wmonit já está rodando? %w", err))
	}
	fmt.Fprintf(os.Stderr, "%s servidor iniciado (pid %d)\n", time.Now().Format(time.DateTime), os.Getpid())
	srv.OnOpen = func(target string) tea.Msg { return ui.OpenMsg{Target: target} }
	m := newModel(cfg, dir, false).WithExec(srv.Exec)
	p := tea.NewProgram(m,
		tea.WithInput(srv.Input()),
		tea.WithOutput(srv.Output()),
		tea.WithFilter(srv.Filter),
		tea.WithoutSignalHandler(),
		tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithWindowSize(120, 40),
	)
	err = srv.Run(p)
	fmt.Fprintf(os.Stderr, "%s servidor encerrado\n", time.Now().Format(time.DateTime))
	if err != nil {
		die(err)
	}
}

const serverUsage = `uso: wmonit server <comando>
  start      Inicia o servidor em segundo plano
  stop       Encerra o servidor
  restart    Reinicia o servidor
  status     Mostra se o servidor está rodando`

func serverCommand(sub string) {
	dir := paths.DataDir()
	switch sub {
	case "start":
		if err := attach.Ensure(dir); err != nil {
			die(err)
		}
		fmt.Println("servidor do wmonit rodando")
	case "stop":
		if err := attach.Stop(dir); err != nil {
			die(err)
		}
		fmt.Println("servidor do wmonit encerrado")
	case "restart":
		if err := attach.Stop(dir); err != nil && err != attach.ErrNotRunning {
			die(err)
		}
		if err := attach.Ensure(dir); err != nil {
			die(err)
		}
		fmt.Println("servidor do wmonit reiniciado")
	case "status":
		v, err := attach.Ping(dir)
		if err != nil {
			die(err)
		}
		state := "build atual"
		if v != attach.Version() {
			state = "build anterior a este executável — `wmonit server restart` para trocar"
		}
		fmt.Printf("servidor do wmonit rodando (%s)\nlog: %s\n", state, attach.LogPath(dir))
	default:
		die(fmt.Errorf("%s", serverUsage))
	}
}

func herdrPlugin(cfg config.Config, cmd string) {
	switch cmd {
	case "install":
		dir, err := plugin.Install(cfg)
		if err != nil {
			die(err)
		}
		fmt.Println("plugin ligado ao herdr a partir de", dir)
		fmt.Println(pluginHelp)
	case "uninstall":
		if err := plugin.Uninstall(cfg); err != nil {
			die(err)
		}
		fmt.Println("plugin desligado do herdr")
	case "manifest":
		exe, _ := os.Executable()
		fmt.Print(plugin.ManifestText(exe, cfg))
	default:
		die(fmt.Errorf("uso: wmonit herdr-plugin install|uninstall|manifest"))
	}
}

const pluginHelp = `
Para abrir o wmonit num popup com uma tecla, adicione ao ~/.config/herdr/config.toml:

  [[keys.command]]
  key = "prefix+m"
  type = "plugin_action"
  command = "wmonit.open"
  description = "wmonit"

Para pular para o próximo workspace que espera você (Claude pedindo algo,
terminado e não visto, novidade no MR/Jira):

  [[keys.command]]
  key = "prefix+a"
  type = "plugin_action"
  command = "wmonit.next"
  description = "próximo workspace que espera você"

E para ver, em cada tarefa da sidebar, os commits à frente (verde) e atrás
(vermelho) da base e as linhas alteradas no working tree:

  [ui.sidebar.spaces]
  rows = [["state_icon", "workspace"], [{ token = "$wm_ahead", fg = "#a6e3a1" }, { token = "$wm_behind", fg = "#f38ba8" }, { token = "$wm_add", fg = "#a6e3a1", dim = true }, { token = "$wm_del", fg = "#f38ba8", dim = true }]]

Depois: herdr server reload-config`

func die(err error) {
	fmt.Fprintln(os.Stderr, "wmonit:", err)
	os.Exit(1)
}
