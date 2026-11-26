// Package hoje é o retrato do GitLab e do Jira que o wmonit aberto grava a
// cada atualização, para quem está de fora (`wmonit today`, o MCP) ler sem
// buscar tudo de novo. Tarefas e workspaces não entram: quem lê pega o
// estado vivo deles direto.
package hoje

import (
	"path/filepath"
	"time"

	"github.com/timmers/wmonit/internal/store"
)

type MR struct {
	Ref     string    `json:"ref"`
	Title   string    `json:"title"`
	URL     string    `json:"url"`
	Jira    string    `json:"jira,omitempty"`
	Status  string    `json:"status,omitempty"`
	Updated time.Time `json:"updated"`
}

type Issue struct {
	Key      string `json:"key"`
	Summary  string `json:"summary"`
	Status   string `json:"status"`
	Priority string `json:"priority,omitempty"`
	Due      string `json:"due,omitempty"`
	URL      string `json:"url,omitempty"`
}

type Snapshot struct {
	At            time.Time `json:"at"`
	ReviewPending []MR      `json:"review_pending"`
	MyOpenMRs     []MR      `json:"my_open_mrs"`
	InProgress    []Issue   `json:"in_progress"`
	OtherIssues   []Issue   `json:"other_issues"`
}

func js(dataDir string) store.JSON[Snapshot] {
	return store.JSON[Snapshot]{Path: filepath.Join(dataDir, "hoje.json")}
}

func Save(dataDir string, s Snapshot) error { return js(dataDir).Save(s) }

func Load(dataDir string) (Snapshot, error) { return js(dataDir).Load() }
