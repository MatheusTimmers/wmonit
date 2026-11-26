package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type MRStatus struct {
	State                       string    `json:"state"`
	Draft                       bool      `json:"draft"`
	HasConflicts                bool      `json:"has_conflicts"`
	DetailedMergeStatus         string    `json:"detailed_merge_status"`
	BlockingDiscussionsResolved bool      `json:"blocking_discussions_resolved"`
	WebURL                      string    `json:"web_url"`
	SHA                         string    `json:"sha"`
	UserNotesCount              int       `json:"user_notes_count"`
	ApprovalsLeft               int       `json:"-"`
	At                          time.Time `json:"-"`
}

func (s *MRStatus) Problems() []string {
	if s == nil {
		return nil
	}
	var out []string
	switch s.State {
	case "merged":
		return []string{"MR mergeado"}
	case "closed":
		return []string{"MR fechado"}
	}
	if s.HasConflicts {
		out = append(out, "conflito com a branch de destino")
	}
	if !s.BlockingDiscussionsResolved {
		out = append(out, "threads abertas")
	}
	if s.ApprovalsLeft > 0 {
		out = append(out, fmt.Sprintf("faltam %d aprovação(ões)", s.ApprovalsLeft))
	}
	if s.Draft {
		out = append(out, "draft")
	}
	switch s.DetailedMergeStatus {
	case "need_rebase":
		out = append(out, "precisa de rebase")
	case "requested_changes":
		out = append(out, "mudanças solicitadas")
	}
	return out
}

// Changes descreve o que mudou no MR entre duas leituras do status.
func Changes(prev, cur *MRStatus) []string {
	if prev == nil || cur == nil {
		return nil
	}
	var out []string
	if prev.State != cur.State {
		switch cur.State {
		case "merged":
			out = append(out, "mergeado")
		case "closed":
			out = append(out, "fechado")
		case "opened":
			out = append(out, "reaberto")
		}
	}
	if prev.SHA != "" && cur.SHA != "" && prev.SHA != cur.SHA {
		out = append(out, "novo commit")
	}
	if n := cur.UserNotesCount - prev.UserNotesCount; n > 0 {
		out = append(out, fmt.Sprintf("%d comentário(s) novo(s)", n))
	}
	switch {
	case !prev.HasConflicts && cur.HasConflicts:
		out = append(out, "conflito com a branch de destino")
	case prev.HasConflicts && !cur.HasConflicts:
		out = append(out, "conflito resolvido")
	}
	switch {
	case prev.BlockingDiscussionsResolved && !cur.BlockingDiscussionsResolved:
		out = append(out, "threads abertas")
	case !prev.BlockingDiscussionsResolved && cur.BlockingDiscussionsResolved:
		out = append(out, "threads resolvidas")
	}
	switch {
	case prev.ApprovalsLeft > 0 && cur.ApprovalsLeft == 0:
		out = append(out, "aprovado")
	case cur.ApprovalsLeft > prev.ApprovalsLeft:
		out = append(out, "aprovação removida")
	}
	switch {
	case prev.Draft && !cur.Draft:
		out = append(out, "saiu de draft")
	case !prev.Draft && cur.Draft:
		out = append(out, "voltou para draft")
	}
	return out
}

func (s *MRStatus) Ready() bool {
	return s != nil && s.State == "opened" && s.DetailedMergeStatus == "mergeable" && len(s.Problems()) == 0
}

func (c *Client) MRStatus(ctx context.Context, projectID, iid int) (*MRStatus, error) {
	return c.mrStatus(ctx, fmt.Sprint(projectID), iid)
}

// MRStatusByPath lê o MR pelo caminho do projeto ("grupo/repo") — para o MR
// que já saiu das listas de abertos (mergeado/fechado) e do qual a sessão só
// guardou o link.
func (c *Client) MRStatusByPath(ctx context.Context, project string, iid int) (*MRStatus, error) {
	return c.mrStatus(ctx, url.PathEscape(project), iid)
}

// MRFromURL extrai projeto e número do link web de um MR
// (https://host/grupo/repo/-/merge_requests/123).
func MRFromURL(webURL string) (project string, iid int, ok bool) {
	u, err := url.Parse(webURL)
	if err != nil {
		return "", 0, false
	}
	proj, rest, found := strings.Cut(strings.Trim(u.Path, "/"), "/-/merge_requests/")
	if !found || proj == "" {
		return "", 0, false
	}
	rest, _, _ = strings.Cut(rest, "/")
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return proj, n, true
}

// JiraKeyOfMR devolve a task do título do MR ("grupo/repo", número).
func (c *Client) JiraKeyOfMR(ctx context.Context, project string, iid int) (string, error) {
	var mr MR
	if err := c.get(ctx, fmt.Sprintf("/projects/%s/merge_requests/%d", url.PathEscape(project), iid), nil, &mr); err != nil {
		return "", err
	}
	if k := mr.JiraKey(); k != "" {
		return k, nil
	}
	return "", fmt.Errorf("%s!%d: título do MR sem task", project, iid)
}

func (c *Client) mrStatus(ctx context.Context, project string, iid int) (*MRStatus, error) {
	var st MRStatus
	base := fmt.Sprintf("/projects/%s/merge_requests/%d", project, iid)
	if err := c.get(ctx, base, nil, &st); err != nil {
		return nil, err
	}
	var ap struct {
		ApprovalsLeft int `json:"approvals_left"`
	}
	if c.get(ctx, base+"/approvals", nil, &ap) == nil {
		st.ApprovalsLeft = ap.ApprovalsLeft
	}
	st.At = time.Now()
	return &st, nil
}

type NewMR struct {
	Project      string
	SourceBranch string
	TargetBranch string
	Title        string
	Description  string
	Draft        bool
}

func (c *Client) CreateMR(ctx context.Context, n NewMR) (*MR, error) {
	if c.base == "" || c.token == "" {
		return nil, fmt.Errorf("GitLab não configurado")
	}
	title := n.Title
	if n.Draft && !strings.HasPrefix(strings.ToLower(title), "draft:") {
		title = "Draft: " + title
	}
	body := map[string]any{
		"source_branch":        n.SourceBranch,
		"target_branch":        n.TargetBranch,
		"title":                title,
		"description":          n.Description,
		"remove_source_branch": true,
	}
	if n.TargetBranch == "" {
		var p struct {
			DefaultBranch string `json:"default_branch"`
		}
		if err := c.get(ctx, "/projects/"+url.PathEscape(n.Project), nil, &p); err != nil {
			return nil, err
		}
		body["target_branch"] = p.DefaultBranch
	}
	var mr MR
	if err := c.post(ctx, "/projects/"+url.PathEscape(n.Project)+"/merge_requests", body, &mr); err != nil {
		return nil, err
	}
	return &mr, nil
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.base+"/api/v4"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("PRIVATE-TOKEN", c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("GitLab %s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func ProjectPath(remote string) string {
	r := strings.TrimSpace(remote)
	r = strings.TrimSuffix(r, ".git")
	if u, err := url.Parse(r); err == nil && u.Host != "" {
		return strings.Trim(u.Path, "/")
	}
	if i := strings.Index(r, ":"); i >= 0 && !strings.Contains(r[:i], "/") {
		return strings.Trim(r[i+1:], "/")
	}
	return ""
}
