// Package atencao guarda o que cada workspace espera de você: o Claude
// terminou a vez ou pediu algo (hooks do Claude Code, via `wmonit ws event`)
// ou chegou novidade no MR/Jira da tarefa (wmonit). Um arquivo por sessão e
// tipo: cada arquivo tem um só processo que grava.
package atencao

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	KindPedido = "pedido" // o Claude pede permissão ou resposta
	KindMR     = "mr"     // mudança no MR da tarefa
	KindJira   = "jira"   // mudança de status da issue da tarefa
	KindFim    = "fim"    // o Claude terminou a vez
)

// maxAge: aviso que ninguém viu em dois dias perdeu o sentido.
const maxAge = 48 * time.Hour

type Entry struct {
	Session string    `json:"session"`
	Kind    string    `json:"kind"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
}

// Rank ordena por urgência: pedido do Claude bloqueia o trabalho, novidade
// de MR/Jira pede ação, fim de vez só avisa.
func (e Entry) Rank() int {
	switch e.Kind {
	case KindPedido:
		return 0
	case KindMR, KindJira:
		return 1
	}
	return 2
}

func Dir(dataDir string) string { return filepath.Join(dataDir, "atencao") }

func file(dir, session, kind string) string {
	return filepath.Join(dir, session+"."+kind+".json")
}

// Put grava de forma atômica: quem lê nunca vê o arquivo pela metade.
func Put(dir string, e Entry) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	name := file(dir, e.Session, e.Kind)
	if err := os.WriteFile(name+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(name+".tmp", name)
}

// Clear apaga os avisos da sessão; sem kinds, todos.
func Clear(dir, session string, kinds ...string) {
	if len(kinds) == 0 {
		names, _ := filepath.Glob(filepath.Join(dir, session+".*.json"))
		for _, n := range names {
			os.Remove(n)
		}
		return
	}
	for _, k := range kinds {
		os.Remove(file(dir, session, k))
	}
}

// List devolve os avisos do mais velho para o mais novo, apagando os vencidos.
func List(dir string) []Entry {
	names, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var out []Entry
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			continue
		}
		var e Entry
		if json.Unmarshal(data, &e) != nil || time.Since(e.At) > maxAge {
			os.Remove(n)
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// Top devolve o aviso mais urgente da sessão (o mais novo entre os de mesma
// urgência).
func Top(entries []Entry, session string) (Entry, bool) {
	var best Entry
	found := false
	for _, e := range entries {
		if e.Session != session {
			continue
		}
		if !found || e.Rank() < best.Rank() || e.Rank() == best.Rank() && e.At.After(best.At) {
			best, found = e, true
		}
	}
	return best, found
}

// Line resume um texto do Claude numa linha: a última linha não vazia,
// sem marcação de markdown.
func Line(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.NewReplacer("**", "", "`", "").Replace(lines[i])
		l = strings.Trim(strings.TrimSpace(l), "*_#>- ")
		if l == "" {
			continue
		}
		r := []rune(strings.Join(strings.Fields(l), " "))
		if len(r) > n {
			return string(r[:n-1]) + "…"
		}
		return string(r)
	}
	return ""
}
