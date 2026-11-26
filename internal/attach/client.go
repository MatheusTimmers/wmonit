package attach

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

const (
	dialTimeout  = 2 * time.Second
	startTimeout = 15 * time.Second
	stopTimeout  = 10 * time.Second
	resizeEvery  = 250 * time.Millisecond
)

// Modos que a TUI do wmonit usa (tela alternativa, mouse, colagem). O
// renderer do servidor só os liga uma vez; cada terminal que conecta liga
// por conta própria e desliga ao sair.
var (
	setupSeq = ansi.SetModeAltScreenSaveCursor + ansi.ResetModeTextCursorEnable +
		ansi.SetModeBracketedPaste + ansi.SetModeMouseButtonEvent + ansi.SetModeMouseExtSgr
	resetSeq = ansi.ResetModifyOtherKeys + ansi.PopKittyKeyboard(1) +
		ansi.ResetModeMouseButtonEvent + ansi.ResetModeMouseAnyEvent + ansi.ResetModeMouseExtSgr +
		ansi.ResetModeBracketedPaste + ansi.SetModeTextCursorEnable + ansi.ResetModeAltScreenSaveCursor +
		ansi.SetWindowTitle("")
)

// Attach liga este terminal ao servidor (subindo-o se preciso) até o usuário
// sair. Devolve um aviso para mostrar depois de o terminal voltar ao normal.
func Attach(dataDir, open string) (string, error) {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return "", errors.New("o wmonit precisa de um terminal")
	}
	if err := Ensure(dataDir); err != nil {
		return "", err
	}
	nc, err := dial(pipeName(dataDir), dialTimeout)
	if err != nil {
		return "", err
	}
	defer nc.Close()
	c := &conn{rw: nc}

	w, h := termSize()
	if err := c.sendJSON(frameHello, hello{size: size{w, h}, Open: open, Version: Version(), Pids: ancestors()}); err != nil {
		return "", err
	}
	typ, payload, err := readFrame(nc)
	if err != nil || typ != frameHello {
		return "", fmt.Errorf("o servidor do wmonit não respondeu: %v", err)
	}
	var reply helloReply
	_ = json.Unmarshal(payload, &reply)
	warn := ""
	if v := Version(); reply.Version != "" && v != "" && reply.Version != v {
		warn = "o servidor do wmonit roda um build anterior a este — `wmonit server restart` para trocar"
	}

	tst, err := enterRaw()
	if err != nil {
		return "", err
	}
	os.Stdout.WriteString(setupSeq)
	defer func() {
		os.Stdout.WriteString(resetSeq)
		tst.restore()
	}()

	in, err := startInput(c)
	if err != nil {
		return "", err
	}
	defer func() { in.stop() }()
	done := make(chan struct{})
	defer close(done)
	go watchSize(c, w, h, done)

	for {
		typ, payload, err := readFrame(nc)
		if err != nil {
			return "", errors.New("a conexão com o servidor do wmonit caiu")
		}
		switch typ {
		case frameOutput:
			os.Stdout.Write(payload)
		case frameBye:
			if reason := string(payload); reason != "" {
				return reason, nil
			}
			return warn, nil
		case frameExec:
			var req execReq
			_ = json.Unmarshal(payload, &req)
			in.stop()
			os.Stdout.WriteString(resetSeq)
			tst.restore()
			runErr := runExec(req)
			if tst, err = enterRaw(); err != nil {
				return "", err
			}
			os.Stdout.WriteString(setupSeq)
			if in, err = startInput(c); err != nil {
				return "", err
			}
			d := execDone{}
			if runErr != nil {
				d.Err = runErr.Error()
			}
			_ = c.sendJSON(frameExecDone, d)
			w, h := termSize()
			_ = c.sendJSON(frameResize, size{w, h})
		}
	}
}

func runExec(req execReq) error {
	if req.Path == "" || len(req.Args) == 0 {
		return errors.New("comando vazio")
	}
	cmd := exec.Command(req.Path, req.Args[1:]...)
	cmd.Dir = req.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// input repassa o teclado ao servidor. Para (cancelando a leitura) enquanto o
// editor usa o terminal, senão os dois disputariam as teclas.
type input struct {
	r interface {
		io.Reader
		Cancel() bool
		Close() error
	}
	done chan struct{}
}

func startInput(c *conn) (*input, error) {
	r, err := uv.NewCancelReader(os.Stdin)
	if err != nil {
		return nil, err
	}
	in := &input{r: r, done: make(chan struct{})}
	go func() {
		defer close(in.done)
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				if c.send(frameInput, append([]byte(nil), buf[:n]...)) != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return in, nil
}

func (in *input) stop() {
	if in == nil || in.r == nil {
		return
	}
	in.r.Cancel()
	select {
	case <-in.done:
	case <-time.After(500 * time.Millisecond):
	}
	in.r.Close()
	in.r = nil
}

func termSize() (int, int) {
	w, h, err := term.GetSize(os.Stdout.Fd())
	if err != nil || w <= 0 || h <= 0 {
		return 80, 24
	}
	return w, h
}

// watchSize avisa o servidor quando a janela muda (no Windows não há
// SIGWINCH).
func watchSize(c *conn, w, h int, done <-chan struct{}) {
	t := time.NewTicker(resizeEvery)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			nw, nh := termSize()
			if nw != w || nh != h {
				w, h = nw, nh
				if c.sendJSON(frameResize, size{w, h}) != nil {
					return
				}
			}
		}
	}
}

// Ping devolve a versão do servidor que está rodando.
func Ping(dataDir string) (string, error) {
	nc, err := dial(pipeName(dataDir), dialTimeout)
	if err != nil {
		return "", ErrNotRunning
	}
	defer nc.Close()
	c := &conn{rw: nc}
	if err := c.send(framePing, nil); err != nil {
		return "", err
	}
	typ, payload, err := readFrame(nc)
	if err != nil || typ != framePing {
		return "", fmt.Errorf("o servidor do wmonit não respondeu ao ping: %v", err)
	}
	return string(payload), nil
}

// OpenInTerminal entrega o alvo (`--open`) ao wmonit já aberto num
// terminal. Devolve false, sem erro, quando o servidor não roda ou nenhum
// terminal está conectado; pids são o processo daquele terminal e os
// ancestrais dele.
func OpenInTerminal(dataDir, target string) (pids []int, ok bool, err error) {
	nc, err := dial(pipeName(dataDir), dialTimeout)
	if err != nil {
		return nil, false, nil
	}
	defer nc.Close()
	c := &conn{rw: nc}
	if err := c.send(frameOpen, []byte(target)); err != nil {
		return nil, false, err
	}
	typ, payload, err := readFrame(nc)
	if err != nil || typ != frameOpen {
		// servidor de um build anterior: não conhece o pedido
		return nil, false, nil
	}
	var r openReply
	if err := json.Unmarshal(payload, &r); err != nil {
		return nil, false, err
	}
	return r.Pids, r.Attached, nil
}

// Ensure sobe o servidor em segundo plano se ele não estiver rodando.
func Ensure(dataDir string) error {
	if _, err := Ping(dataDir); err == nil {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logf, err := os.OpenFile(LogPath(dataDir), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd, err := startDetached(func() *exec.Cmd {
		cmd := exec.Command(exe, "serve")
		// Pasta de dados como cwd: um cwd dentro de um worktree impediria
		// removê-lo enquanto o servidor roda.
		cmd.Dir = dataDir
		cmd.Env = withoutEnv(os.Environ(), "WMONIT_OPEN")
		cmd.Stdout, cmd.Stderr = logf, logf
		return cmd
	})
	if err != nil {
		return fmt.Errorf("subindo o servidor do wmonit: %w", err)
	}
	_ = cmd.Process.Release()
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		if _, err := Ping(dataDir); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("o servidor do wmonit não subiu em %s — veja %s", startTimeout, LogPath(dataDir))
}

// Stop encerra o servidor e espera ele sair.
func Stop(dataDir string) error {
	nc, err := dial(pipeName(dataDir), dialTimeout)
	if err != nil {
		return ErrNotRunning
	}
	c := &conn{rw: nc}
	err = c.send(frameStop, nil)
	if err == nil {
		_, _, _ = readFrame(nc)
	}
	nc.Close()
	if err != nil {
		return err
	}
	deadline := time.Now().Add(stopTimeout)
	for time.Now().Before(deadline) {
		if _, err := Ping(dataDir); err != nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("o servidor do wmonit não encerrou em %s", stopTimeout)
}

func LogPath(dataDir string) string { return filepath.Join(dataDir, "server.log") }

func withoutEnv(env []string, name string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), name+"=") {
			out = append(out, kv)
		}
	}
	return out
}
