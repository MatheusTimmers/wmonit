// Package away acompanha as issues seguidas que estão fora do projeto da
// equipe, para avisar quando voltarem. Mover de projeto troca a chave, então
// o rastreio é pelo id da issue, que não muda.
package away

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/timmers/wmonit/internal/jira"
	"github.com/timmers/wmonit/internal/store"
)

// keepReturned é por quanto tempo uma issue que voltou segue marcada.
const keepReturned = 7 * 24 * time.Hour

type Entry struct {
	ID       string `json:"id"`
	Key      string `json:"key"`                // chave fora do projeto
	Returned string `json:"returned,omitempty"` // chave nova, depois de voltar
	At       string `json:"at,omitempty"`       // YYYY-MM-DD da volta
}

type Store struct {
	js      store.JSON[[]Entry]
	Entries []Entry
}

// LoadFrom sempre devolve um Store utilizável; o erro só informa a falha
// de leitura (o rastreio recomeça vazio).
func LoadFrom(dir string) (*Store, error) {
	js := store.JSON[[]Entry]{Path: filepath.Join(dir, "away.json")}
	entries, err := js.Load()
	return &Store{js: js, Entries: entries}, err
}

func (s *Store) Save() error { return s.js.Save(s.Entries) }

// IDs devolve os ids rastreados, para o Fetch consultar o estado atual.
func (s *Store) IDs() []string {
	if s == nil {
		return nil
	}
	ids := make([]string, len(s.Entries))
	for i, e := range s.Entries {
		ids[i] = e.ID
	}
	return ids
}

// Get devolve a entrada da issue pelo id.
func (s *Store) Get(id string) (Entry, bool) {
	if s == nil {
		return Entry{}, false
	}
	for _, e := range s.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// Sync aplica o resultado de um refresh: tracked é o estado atual das issues
// rastreadas (pelo id) e following, as abertas que você segue. Marca as que
// voltaram para home, descarta as que deixou de seguir ou foram concluídas
// fora (só com followingOK, senão uma falha de busca esvaziaria o rastreio)
// e passa a rastrear as seguidas que estão fora. Devolve as que voltaram
// nesta rodada e se algo mudou.
func (s *Store) Sync(home string, following, tracked []jira.Issue, followingOK bool, now time.Time) (back []Entry, changed bool) {
	cur := make(map[string]jira.Issue, len(tracked))
	for _, is := range tracked {
		cur[is.ID] = is
	}
	followed := make(map[string]bool, len(following))
	for _, is := range following {
		followed[is.ID] = true
	}
	cutoff := now.Add(-keepReturned).Format("2006-01-02")

	var next []Entry
	for _, e := range s.Entries {
		if is, ok := cur[e.ID]; ok {
			if is.Project() == home {
				if e.Returned == "" {
					e.Returned, e.At = is.Key, now.Format("2006-01-02")
					back = append(back, e)
				}
			} else {
				e.Key, e.Returned, e.At = is.Key, "", ""
			}
		}
		switch {
		case e.Returned != "" && e.At < cutoff:
		case e.Returned == "" && followingOK && !followed[e.ID]:
		default:
			next = append(next, e)
		}
	}
	for _, is := range following {
		if is.ID == "" || is.Project() == home || slices.ContainsFunc(next, func(e Entry) bool { return e.ID == is.ID }) {
			continue
		}
		next = append(next, Entry{ID: is.ID, Key: is.Key})
	}
	changed = !slices.Equal(next, s.Entries)
	s.Entries = next
	return back, changed
}
