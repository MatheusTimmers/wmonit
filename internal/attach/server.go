package attach

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os/exec"
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
)

// Tela gerada antes do primeiro terminal conectar (consultas de capacidade do
// bubbletea, primeiro quadro) fica guardada até ele chegar; depois disso, o
// que sai sem terminal conectado é descartado.
const maxPending = 1 << 20

var errNoTerminal = errors.New("nenhum terminal conectado ao wmonit")

// Server mantém um único programa bubbletea vivo e liga a ele o terminal que
// estiver conectado. Um terminal novo desconecta o anterior.
type Server struct {
	version string
	ln      net.Listener
	prog    *tea.Program
	inR     *io.PipeReader
	inW     *io.PipeWriter

	// OnOpen converte o alvo pedido pelo terminal (`wmonit --open`) numa
	// mensagem para o programa.
	OnOpen func(target string) tea.Msg

	mu       sync.Mutex
	cur      *client
	paused   bool // editor rodando no terminal: a tela não vai para ele
	attached bool // algum terminal já conectou
	pending  []byte
	stopping atomic.Bool
}

type client struct {
	*conn
	gone chan struct{}
	once sync.Once
	exec chan error
	pids []int
}

func (c *client) close() {
	c.once.Do(func() {
		close(c.gone)
		c.rw.Close()
	})
}

// Listen reserva o pipe do servidor. Falha se outro servidor já o ocupa.
func Listen(dataDir string) (*Server, error) {
	ln, err := listen(pipeName(dataDir))
	if err != nil {
		return nil, err
	}
	r, w := io.Pipe()
	return &Server{version: Version(), ln: ln, inR: r, inW: w}, nil
}

// Input e Output são a entrada e a saída do programa bubbletea.
func (s *Server) Input() io.Reader  { return s.inR }
func (s *Server) Output() io.Writer { return outWriter{s} }

// Filter troca o "sair" da TUI por desconectar o terminal: o servidor só
// encerra com `wmonit server stop`.
func (s *Server) Filter(_ tea.Model, msg tea.Msg) tea.Msg {
	switch msg.(type) {
	case tea.QuitMsg, tea.InterruptMsg:
		if s.stopping.Load() {
			return msg
		}
		s.detach(nil, "")
		return nil
	}
	return msg
}

// Exec roda o comando (o editor) no terminal conectado, no lugar do
// tea.ExecProcess, que o rodaria no console oculto do servidor.
func (s *Server) Exec(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
	return func() tea.Msg {
		err := s.runOnClient(c)
		if fn == nil {
			return nil
		}
		return fn(err)
	}
}

func (s *Server) runOnClient(c *exec.Cmd) error {
	s.mu.Lock()
	cl := s.cur
	if cl == nil {
		s.mu.Unlock()
		return errNoTerminal
	}
	cl.exec = make(chan error, 1)
	s.paused = true
	s.mu.Unlock()

	err := cl.sendJSON(frameExec, execReq{Path: c.Path, Args: c.Args, Dir: c.Dir})
	if err == nil {
		select {
		case err = <-cl.exec:
		case <-cl.gone:
			err = errors.New("o terminal desconectou com o editor aberto")
		}
	}

	s.mu.Lock()
	if s.cur == cl {
		s.paused = false
	}
	s.mu.Unlock()
	s.prog.Send(tea.ClearScreen())
	return err
}

// Run atende os terminais enquanto o programa roda e devolve quando ele
// termina (só pelo `wmonit server stop`).
func (s *Server) Run(p *tea.Program) error {
	s.prog = p
	go s.accept()
	_, err := p.Run()
	s.ln.Close()
	s.detach(nil, "o servidor do wmonit foi encerrado")
	s.inW.Close()
	return err
}

func (s *Server) accept() {
	for {
		nc, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(nc)
	}
}

func (s *Server) handle(nc net.Conn) {
	c := &conn{rw: nc}
	typ, payload, err := readFrame(nc)
	if err != nil {
		nc.Close()
		return
	}
	switch typ {
	case framePing:
		_ = c.send(framePing, []byte(s.version))
		nc.Close()
		return
	case frameStop:
		s.stopping.Store(true)
		_ = c.send(frameStop, nil)
		nc.Close()
		s.prog.Quit()
		return
	case frameOpen:
		_ = c.sendJSON(frameOpen, s.open(string(payload)))
		nc.Close()
		return
	case frameHello:
	default:
		nc.Close()
		return
	}
	var h hello
	if json.Unmarshal(payload, &h) != nil {
		nc.Close()
		return
	}
	cl := &client{conn: c, gone: make(chan struct{}), pids: h.Pids}
	if !s.attach(cl) {
		return
	}
	s.prog.Send(tea.WindowSizeMsg{Width: h.Width, Height: h.Height})
	s.prog.Send(tea.ClearScreen())
	if h.Open != "" && s.OnOpen != nil {
		s.prog.Send(s.OnOpen(h.Open))
	}
	for {
		typ, payload, err := readFrame(nc)
		if err != nil {
			s.detach(cl, "")
			return
		}
		switch typ {
		case frameInput:
			if _, err := s.inW.Write(payload); err != nil {
				s.detach(cl, "")
				return
			}
		case frameResize:
			var sz size
			if json.Unmarshal(payload, &sz) == nil && sz.Width > 0 && sz.Height > 0 {
				s.prog.Send(tea.WindowSizeMsg{Width: sz.Width, Height: sz.Height})
			}
		case frameExecDone:
			var d execDone
			_ = json.Unmarshal(payload, &d)
			var err error
			if d.Err != "" {
				err = errors.New(d.Err)
			}
			s.mu.Lock()
			ch := cl.exec
			cl.exec = nil
			s.mu.Unlock()
			if ch != nil {
				ch <- err
			}
		}
	}
}

// open entrega o alvo ao terminal conectado, sem abrir outro; sem terminal
// conectado não faz nada e quem pediu abre um.
func (s *Server) open(target string) openReply {
	s.mu.Lock()
	cl := s.cur
	s.mu.Unlock()
	if cl == nil || target == "" || s.OnOpen == nil {
		return openReply{}
	}
	s.prog.Send(s.OnOpen(target))
	return openReply{Attached: true, Pids: cl.pids}
}

// attach liga o terminal novo e desconecta o anterior. A resposta ao hello
// sai antes de qualquer tela.
func (s *Server) attach(cl *client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := cl.sendJSON(frameHello, helloReply{Version: s.version}); err != nil {
		cl.close()
		return false
	}
	if old := s.cur; old != nil {
		_ = old.send(frameBye, []byte("o wmonit foi aberto em outro terminal"))
		old.close()
	}
	s.cur, s.paused = cl, false
	if !s.attached {
		s.attached = true
		if len(s.pending) > 0 {
			_ = cl.send(frameOutput, s.pending)
		}
		s.pending = nil
	}
	return true
}

// detach desconecta o terminal (o atual, se cl for nil). A conexão fecha
// antes de pegar o lock, para destravar uma escrita de tela presa nela.
func (s *Server) detach(cl *client, reason string) {
	if cl == nil {
		s.mu.Lock()
		cl = s.cur
		s.mu.Unlock()
		if cl == nil {
			return
		}
	}
	_ = cl.send(frameBye, []byte(reason))
	cl.close()
	s.mu.Lock()
	if s.cur == cl {
		s.cur, s.paused = nil, false
	}
	s.mu.Unlock()
}

type outWriter struct{ s *Server }

// Write nunca falha: um terminal que caiu não pode derrubar o renderer. A
// escrita no pipe sai fora do lock, para um terminal lento não travar o
// attach de outro.
func (w outWriter) Write(p []byte) (int, error) {
	s := w.s
	s.mu.Lock()
	cl, paused := s.cur, s.paused
	if cl == nil && !s.attached && len(s.pending)+len(p) <= maxPending {
		s.pending = append(s.pending, p...)
	}
	s.mu.Unlock()
	if cl != nil && !paused {
		if err := cl.send(frameOutput, p); err != nil {
			cl.close()
		}
	}
	return len(p), nil
}
