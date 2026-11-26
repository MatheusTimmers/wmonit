package session

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/timmers/wmonit/internal/paths"
	"github.com/timmers/wmonit/internal/store"
)

type Status string

const (
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
	// StatusArchived: worktree apagado e conversa do Claude guardada; o a
	// recria o worktree e retoma a conversa.
	StatusArchived Status = "archived"
)

const (
	KindIssue = "issue"
	KindMR    = "mr"
	KindFree  = "free"
)

const (
	ModeImplement   = "implement"
	ModeReview      = "review"
	ModeApplyReview = "apply-review"
	ModeSelfReview  = "self-review"
	ModeTicket      = "ticket"
)

type Session struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Key           string `json:"key"`
	URL           string `json:"url,omitempty"`
	Issue         string `json:"issue,omitempty"`
	MR            string `json:"mr,omitempty"`
	Service       string `json:"service"`
	Repo          string `json:"repo"`
	Worktree      string `json:"worktree"`
	Branch        string `json:"branch"`
	SourceProject int    `json:"source_project,omitempty"` // projeto GitLab (fork) de onde vem a branch do MR
	UserNote      string `json:"user_note,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Mode          string `json:"mode,omitempty"`
	Label         string `json:"label,omitempty"`
	Workspace     string `json:"workspace,omitempty"`
	Agent         string `json:"agent,omitempty"`
	PendingPrompt string `json:"pending_prompt,omitempty"`
	ClaudeSession string `json:"claude_session,omitempty"`
	Model         string `json:"model,omitempty"`
	// ReviewedSHA é o commit revisado quando o workspace da revisão fechou:
	// base da re-revisão e de saber que o autor subiu ajustes.
	ReviewedSHA string `json:"reviewed_sha,omitempty"`
	// NotifiedSHA é o commit do MR já avisado, para notificar uma vez só.
	NotifiedSHA string     `json:"notified_sha,omitempty"`
	Status      Status     `json:"status"`
	Created     time.Time  `json:"created"`
	Finished    *time.Time `json:"finished,omitempty"`
	Err         string     `json:"err,omitempty"`
	// Transcript é onde a conversa do Claude estava ao arquivar: o restaurar
	// a devolve para lá, que é onde o --resume procura.
	Transcript string `json:"transcript,omitempty"`
}

func (s Session) Active() bool {
	return s.Status != StatusCompleted && s.Status != StatusCancelled && s.Status != StatusArchived
}

func (s Session) Archived() bool { return s.Status == StatusArchived }

func (s Session) OwnsWorktree() bool {
	return s.Kind != KindFree && s.Worktree != "" && s.Worktree != s.Repo
}

func (s Session) IsReview() bool { return s.Mode == ModeReview }

// IsTicketType diz se o tipo da issue do Jira é de chamado do suporte, que
// abre o workspace já no modo de análise de chamado.
func IsTicketType(issueType string) bool {
	t := strings.ToLower(issueType)
	return strings.Contains(t, "chamado") || strings.Contains(t, "análise") || strings.Contains(t, "analise")
}

// ModeLabel descreve o modo do workspace para as listas e o detalhe.
func (s Session) ModeLabel() string {
	switch {
	case s.Kind == KindFree:
		return "livre"
	case s.Mode == ModeReview:
		return "revisão de MR"
	case s.Mode == ModeApplyReview:
		return "aplicar review"
	case s.Mode == ModeSelfReview:
		return "auto-revisão"
	case s.Mode == ModeTicket:
		return "análise de chamado"
	}
	return "desenvolvimento"
}

func (s Session) IsIssue() bool {
	if s.Kind != "" {
		return s.Kind == KindIssue
	}
	return jiraKeyPattern.MatchString(s.Key)
}

func (s Session) IssueKey() string {
	if s.Issue != "" {
		return s.Issue
	}
	if s.IsIssue() {
		return s.Key
	}
	return ""
}

func (s Session) MRRef() string {
	if s.MR != "" {
		return s.MR
	}
	if s.Kind == KindMR {
		return s.Key
	}
	return ""
}

func (s Session) Name() string {
	switch {
	case s.Label != "":
		return s.Label
	case s.Key != "":
		return s.Key
	}
	return s.Service
}

var jiraKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]*-\d+$`)

func IsJiraKey(s string) bool { return jiraKeyPattern.MatchString(s) }

type Store struct {
	js       store.JSON[[]Session]
	dir      string
	Sessions []Session
}

func (s *Store) Dir() string { return s.dir }

func Load() (*Store, error) { return LoadFrom(paths.DataDir()) }

func LoadFrom(dir string) (*Store, error) {
	js := store.JSON[[]Session]{Path: filepath.Join(dir, "sessions.json")}
	sessions, err := js.Load()
	return &Store{js: js, dir: dir, Sessions: sessions}, err
}

func (s *Store) Save() error { return s.js.Save(s.Sessions) }

func NewID(key string) string {
	slug := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			return r
		}
		return '-'
	}, key)
	return slug + "-" + time.Now().Format("20060102-150405")
}

func (s *Store) Add(sess Session) {
	s.Sessions = append(s.Sessions, sess)
}

func (s *Store) Get(id string) (Session, bool) {
	for i := range s.Sessions {
		if s.Sessions[i].ID == id {
			return s.Sessions[i], true
		}
	}
	return Session{}, false
}

func (s *Store) Update(id string, fn func(*Session)) bool {
	for i := range s.Sessions {
		if s.Sessions[i].ID == id {
			fn(&s.Sessions[i])
			return true
		}
	}
	return false
}

func (s *Store) Delete(id string) {
	for i := range s.Sessions {
		if s.Sessions[i].ID == id {
			s.Sessions = append(s.Sessions[:i], s.Sessions[i+1:]...)
			return
		}
	}
}

func (s *Store) HasActiveFor(key string) bool {
	if key == "" {
		return false
	}
	for _, sess := range s.Sessions {
		if sess.Key == key && sess.Active() {
			return true
		}
	}
	return false
}

// ActiveOnBranch acha a sessão ativa (não livre) que já usa branch no repo
// service — um segundo worktree na mesma branch o git recusa. A mesma branch em
// outro repo (tarefa com MR em vários repos) não conflita.
func (s *Store) ActiveOnBranch(service, branch string) (Session, bool) {
	if branch == "" {
		return Session{}, false
	}
	for _, sess := range s.Sessions {
		if sess.Active() && sess.Kind != KindFree && sess.Branch == branch && strings.EqualFold(sess.Service, service) {
			return sess, true
		}
	}
	return Session{}, false
}

func (s *Store) ByWorkspace(workspaceID string) (Session, bool) {
	for _, sess := range s.Sessions {
		if sess.Active() && sess.Workspace == workspaceID {
			return sess, true
		}
	}
	return Session{}, false
}

func (s *Store) LabelTaken(label string) bool {
	for _, sess := range s.Sessions {
		if sess.Active() && strings.EqualFold(sess.Label, label) {
			return true
		}
	}
	return false
}
