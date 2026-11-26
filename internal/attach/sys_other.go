//go:build !windows

package attach

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
)

func socketPath(name string) string { return filepath.Join(os.TempDir(), name+".sock") }

func listen(name string) (net.Listener, error) {
	path := socketPath(name)
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		c.Close()
		return nil, errors.New("o servidor do wmonit já está rodando")
	}
	_ = os.Remove(path)
	return net.Listen("unix", path)
}

func dial(name string, timeout time.Duration) (net.Conn, error) {
	return net.DialTimeout("unix", socketPath(name), timeout)
}

func startDetached(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	cmd := newCmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, cmd.Start()
}

type termState struct{ st *term.State }

func enterRaw() (*termState, error) {
	st, err := term.MakeRaw(os.Stdin.Fd())
	return &termState{st: st}, err
}

func (t *termState) restore() {
	if t != nil && t.st != nil {
		_ = term.Restore(os.Stdin.Fd(), t.st)
	}
}

// ancestors devolve este processo e o pai dele.
func ancestors() []int { return []int{os.Getpid(), os.Getppid()} }
