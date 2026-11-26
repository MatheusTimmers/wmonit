//go:build windows

package attach

import (
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func pipePath(name string) string { return `\\.\pipe\` + name }

// listen cria o pipe só para o usuário atual. O go-winio cria a primeira
// instância com FILE_FLAG_FIRST_PIPE_INSTANCE: um segundo servidor falha.
func listen(name string) (net.Listener, error) {
	cfg := &winio.PipeConfig{}
	if sid, err := userSID(); err == nil {
		cfg.SecurityDescriptor = "D:P(A;;GA;;;SY)(A;;GA;;;" + sid + ")"
	}
	return winio.ListenPipe(pipePath(name), cfg)
}

func dial(name string, timeout time.Duration) (net.Conn, error) {
	return winio.DialPipe(pipePath(name), &timeout)
}

func userSID() (string, error) {
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// startDetached sobe o servidor sem janela, fora do grupo de processos (o
// Ctrl+C do terminal não o alcança) e, se der, fora do job do terminal — um
// popup do herdr que fecha não pode levar o servidor junto.
func startDetached(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	const flags = windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW
	cmd := newCmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | windows.CREATE_BREAKAWAY_FROM_JOB}
	if err := cmd.Start(); err == nil {
		return cmd, nil
	}
	// Job que não permite sair dele: sobe dentro mesmo.
	cmd = newCmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
	return cmd, cmd.Start()
}

// termState guarda o modo da saída do console para restaurar ao sair. A
// entrada em modo cru fica a cargo do leitor do ultraviolet (startInput).
type termState struct {
	out  windows.Handle
	mode uint32
	ok   bool
}

func enterRaw() (*termState, error) {
	h := windows.Handle(os.Stdout.Fd())
	t := &termState{out: h}
	if err := windows.GetConsoleMode(h, &t.mode); err != nil {
		return t, nil
	}
	t.ok = true
	err := windows.SetConsoleMode(h, t.mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.DISABLE_NEWLINE_AUTO_RETURN)
	return t, err
}

func (t *termState) restore() {
	if t != nil && t.ok {
		_ = windows.SetConsoleMode(t.out, t.mode)
	}
}

// ancestors devolve este processo e os ancestrais dele (o shell, a aba do
// terminal), do mais próximo ao mais distante.
func ancestors() []int {
	pids := []int{os.Getpid()}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return pids
	}
	defer windows.CloseHandle(snap)
	parent := map[uint32]uint32{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		parent[e.ProcessID] = e.ParentProcessID
	}
	seen := map[uint32]bool{}
	for p := uint32(os.Getpid()); len(pids) < 16; {
		pp, ok := parent[p]
		if !ok || pp == 0 || seen[pp] {
			break
		}
		seen[pp] = true
		pids = append(pids, int(pp))
		p = pp
	}
	return pids
}
