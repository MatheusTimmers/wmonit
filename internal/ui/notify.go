package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/gen2brain/beeep"
)

// Os testes trocam por funções vazias (TestMain) para não disparar toast.
var (
	desktopNotify = beeep.Notify
	desktopAlert  = beeep.Alert
)

// notifyCmd dispara uma notificação de desktop sem bloquear a UI. O beeep
// usa o toast nativo no Windows e o notify-send no Linux; falhas são
// silenciosas (ambiente sem suporte a notificação não deve quebrar o app).
func notifyCmd(title, body string) tea.Cmd {
	return func() tea.Msg {
		_ = desktopNotify(title, body, "")
		return nil
	}
}

// alertCmd é o notifyCmd com som: o toast do Notify é mudo e some em ~5s,
// fácil de perder quando é a hora de uma tarefa.
func alertCmd(title, body string) tea.Cmd {
	return func() tea.Msg {
		_ = desktopAlert(title, body, "")
		return nil
	}
}
