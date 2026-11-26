package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/timmers/wmonit/internal/tasks"
)

// cmdCount conta os comandos de um checkReminders (nil = nenhum alerta).
func cmdCount(cmd tea.Cmd) int {
	if cmd == nil {
		return 0
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		return len(b)
	}
	return 1
}

// O lembrete importante repete a cada checagem até a tarefa ser concluída;
// o comum toca uma vez só.
func TestRemindersRepeatUntilDone(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	due, hm := past.Format("2006-01-02"), past.Format("15:04")
	m := Model{
		store: &tasks.Store{Tasks: []tasks.Task{
			{Text: "release", Due: due, DueTime: hm, Priority: tasks.PriorityHigh},
			{Text: "café", Due: due, DueTime: hm},
		}},
		alert: alertState{notified: map[string]bool{}},
	}
	if got := cmdCount(m.checkReminders()); got != 2 {
		t.Fatalf("1ª checagem: esperado 2 alertas, veio %d", got)
	}
	for i := 0; i < 3; i++ {
		if got := cmdCount(m.checkReminders()); got != 1 {
			t.Fatalf("checagem %d: só o importante deveria repetir, veio %d", i+2, got)
		}
	}
	m.store.Tasks[0].Done = true
	if got := cmdCount(m.checkReminders()); got != 0 {
		t.Fatalf("concluída não deveria alertar, veio %d", got)
	}
}

// "importante" no texto, sem marcador, já entra na repetição.
func TestRemindersInferredPriorityRepeats(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s, err := tasks.Load()
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := s.Add("importante: fazer o release @" + past.Format("2006-01-02") + " " + past.Format("15:04")); err != nil {
		t.Fatal(err)
	}
	m := Model{store: s, alert: alertState{notified: map[string]bool{}}}
	for i := 0; i < 3; i++ {
		if got := cmdCount(m.checkReminders()); got != 1 {
			t.Fatalf("checagem %d: esperado 1 alerta, veio %d", i+1, got)
		}
	}
}
