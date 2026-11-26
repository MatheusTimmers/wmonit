// Package browser abre uma URL no navegador padrão, para a UI e para as ações
// do plugin do herdr.
package browser

import (
	"os/exec"
	"runtime"
)

// Open abre u sem esperar o navegador.
func Open(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
