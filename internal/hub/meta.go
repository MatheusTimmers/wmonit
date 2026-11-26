package hub

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/session"
	"github.com/timmers/wmonit/internal/worktree"
)

const MetaSource = "wmonit"

// wm_ci e wm_git não são mais publicados (pipeline não é usado; wm_git virou
// wm_ahead/wm_behind/wm_add/wm_del); ficam na lista para o valor antigo ser
// limpo no herdr.
// wm_mr_url não aparece na sidebar: é o link do MR para quem lê o workspace
// de fora (wmonit ws info), sem consultar o GitLab de novo.
var TokenNames = []string{"wm_task", "wm_jira", "wm_mr", "wm_mr_url", "wm_ci", "wm_git", "wm_todo", "wm_ahead", "wm_behind", "wm_add", "wm_del"}

type MetaInput struct {
	Session    session.Session
	JiraStatus string
	MR         *gitlab.MR
	MRStatus   *gitlab.MRStatus
	Git        *worktree.Info
}

func Tokens(in MetaInput) map[string]string {
	t := map[string]string{}
	for _, n := range TokenNames {
		t[n] = ""
	}
	s := in.Session
	if s.Key != "" {
		t["wm_task"] = s.Key
	}
	if k := s.IssueKey(); k != "" && in.JiraStatus != "" {
		t["wm_jira"] = in.JiraStatus
	}
	ref := s.MRRef()
	if in.MR != nil {
		ref = in.MR.ShortRef()
	}
	if ref != "" {
		t["wm_mr"] = ref
	}
	switch {
	case in.MR != nil && in.MR.WebURL != "":
		t["wm_mr_url"] = in.MR.WebURL
	case in.MRStatus != nil && in.MRStatus.WebURL != "":
		t["wm_mr_url"] = in.MRStatus.WebURL
	case s.Kind == session.KindMR:
		t["wm_mr_url"] = s.URL
	}
	// cada número num token próprio: a cor (verde/vermelho) é do config do herdr
	if g := in.Git; g != nil {
		t["wm_ahead"] = signed("↑", g.ToPush)
		t["wm_behind"] = signed("↓", g.ToPull)
		t["wm_add"] = signed("+", g.Added)
		t["wm_del"] = signed("-", g.Deleted)
	}
	if p := in.MRStatus.Problems(); len(p) > 0 {
		t["wm_todo"] = clip(strings.Join(p, " · "), 80)
	} else if in.MRStatus.Ready() {
		t["wm_todo"] = "pronto para merge"
	}
	return t
}

// signed devolve "" para zero: token vazio some da linha.
func signed(prefix string, n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%s%d", prefix, n)
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func TokensChanged(old, next map[string]string) map[string]string {
	diff := map[string]string{}
	for k, v := range next {
		if old[k] != v {
			diff[k] = v
		}
	}
	return diff
}

func CurrentTokens(ws map[string]string) map[string]string {
	cur := map[string]string{}
	for _, n := range TokenNames {
		cur[n] = ws[n]
	}
	return cur
}
