package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Client struct {
	base  string
	token string
	http  *http.Client
}

func New(base, token string) *Client {
	return &Client{
		base:  strings.TrimRight(base, "/"),
		token: token,
		http:  &http.Client{Timeout: 15 * time.Second},
	}
}

type MR struct {
	IID          int    `json:"iid"`
	ProjectID    int    `json:"project_id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	WebURL       string `json:"web_url"`
	SourceBranch string `json:"source_branch"`
	// SourceProjectID é o projeto de onde vem a branch — o fork do autor
	// quando difere de ProjectID (o projeto alvo).
	SourceProjectID int `json:"source_project_id"`
	References      struct {
		Full string `json:"full"`
	} `json:"references"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	MergedAt            *time.Time `json:"merged_at"`
	Draft               bool       `json:"draft"`
	HasConflicts        bool       `json:"has_conflicts"`
	DetailedMergeStatus string     `json:"detailed_merge_status"`
	TargetBranch        string     `json:"target_branch"`
	SHA                 string     `json:"sha"`
	// BlockingDiscussionsResolved vem na listagem; nil quando ausente.
	BlockingDiscussionsResolved *bool `json:"blocking_discussions_resolved"`
}

// OpenThreads diz se o MR tem threads bloqueantes sem resolver.
func (mr MR) OpenThreads() bool {
	return mr.BlockingDiscussionsResolved != nil && !*mr.BlockingDiscussionsResolved
}

// Note é um comentário de um MR.
type Note struct {
	Body   string `json:"body"`
	System bool   `json:"system"`
	Author struct {
		Name string `json:"name"`
	} `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

type user struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
}

type Todo struct {
	ID         int       `json:"id"`
	ActionName string    `json:"action_name"` // review_requested, mentioned, build_failed, assigned…
	TargetType string    `json:"target_type"` // MergeRequest, Issue, Commit…
	TargetURL  string    `json:"target_url"`
	Body       string    `json:"body"`
	State      string    `json:"state"`
	CreatedAt  time.Time `json:"created_at"`
	Author     struct {
		Name string `json:"name"`
	} `json:"author"`
	Target struct {
		Title      string `json:"title"`
		References struct {
			Full string `json:"full"`
		} `json:"references"`
	} `json:"target"`
}

type Summary struct {
	Username      string
	OpenMRs       []MR
	Merged        []MR
	Closed        []MR
	ReviewPending []MR
	Todos         []Todo
}

func (s *Summary) Mine() []MR {
	seen := map[string]bool{}
	var out []MR
	for _, mr := range append(append(append([]MR{}, s.OpenMRs...), s.Merged...), s.Closed...) {
		id := fmt.Sprintf("%d-%d", mr.ProjectID, mr.IID)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, mr)
	}
	return out
}

func (mr MR) MergedTime() time.Time {
	if mr.MergedAt != nil {
		return *mr.MergedAt
	}
	return mr.UpdatedAt
}

var (
	jiraKeyRe = regexp.MustCompile(`#([A-Za-z][A-Za-z0-9]*-\d+)`)
	kindRe    = regexp.MustCompile(`\[([^\]]+)\]`)
	releaseRe = regexp.MustCompile(`^v\d+(\.\d+)+$`)
)

// IsRelease diz se o MR cria uma tag — título só com a versão ("v3.0.429.0").
func (mr MR) IsRelease() bool {
	return releaseRe.MatchString(strings.TrimSpace(mr.Title))
}

// JiraKey extrai a chave da issue do título ("#GAR-123" → "GAR-123").
func (mr MR) JiraKey() string {
	m := jiraKeyRe.FindStringSubmatch(mr.Title)
	if m == nil {
		return ""
	}
	return strings.ToUpper(m[1])
}

// Kind extrai o tipo do MR ("[feature]" → "feature").
func (mr MR) Kind() string {
	ms := kindRe.FindAllStringSubmatch(mr.Title, -1)
	if len(ms) == 0 {
		return ""
	}
	return strings.ToLower(ms[len(ms)-1][1])
}

// ShortTitle devolve o título sem a chave Jira e o tipo.
func (mr MR) ShortTitle() string {
	t := jiraKeyRe.ReplaceAllString(mr.Title, "")
	t = kindRe.ReplaceAllString(t, "")
	return strings.Join(strings.Fields(t), " ")
}

// ShortRef encurta a referência do MR ("Roteamento/hades!9470" → "hades!9470").
func (mr MR) ShortRef() string {
	ref := mr.References.Full
	if ref == "" {
		return fmt.Sprintf("!%d", mr.IID)
	}
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		ref = ref[i+1:]
	}
	return ref
}

// Project extrai o nome do projeto da referência do MR
// ("Roteamento/hades!9470" → "hades").
func (mr MR) Project() string {
	ref := mr.References.Full
	if i := strings.Index(ref, "!"); i >= 0 {
		ref = ref[:i]
	}
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		ref = ref[i+1:]
	}
	return ref
}

// getResp faz o GET e devolve a resposta com o body aberto (status já
// validado) — a paginação precisa dos headers além do corpo.
func (c *Client) getResp(ctx context.Context, path string, q url.Values) (*http.Response, error) {
	u := c.base + "/api/v4" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("PRIVATE-TOKEN", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return nil, fmt.Errorf("GitLab %s: HTTP %d: %s", path, resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("GitLab %s: HTTP %d", path, resp.StatusCode)
	}
	return resp, nil
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	resp, err := c.getResp(ctx, path, q)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(out)
}

const maxPages = 5

// listMRs busca /merge_requests seguindo a paginação (X-Next-Page) — sem
// isso as métricas subcontam assim que um período passa de uma página.
func (c *Client) listMRs(ctx context.Context, q url.Values) ([]MR, error) {
	q.Set("per_page", "100")
	var all []MR
	page := "1"
	for range maxPages {
		q.Set("page", page)
		resp, err := c.getResp(ctx, "/merge_requests", q)
		if err != nil {
			return nil, err
		}
		var batch []MR
		err = json.NewDecoder(resp.Body).Decode(&batch)
		next := resp.Header.Get("X-Next-Page")
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if next == "" {
			break
		}
		page = next
	}
	return all, nil
}

// Project é o mínimo de um projeto que o worktree precisa para buscar a
// branch dele.
type Project struct {
	PathWithNamespace string `json:"path_with_namespace"`
	SSHURL            string `json:"ssh_url_to_repo"`
}

// Namespace é o dono do projeto ("gretamal/hades" → "gretamal").
func (p Project) Namespace() string {
	if i := strings.Index(p.PathWithNamespace, "/"); i >= 0 {
		return p.PathWithNamespace[:i]
	}
	return p.PathWithNamespace
}

// Project busca o projeto id (path e URL ssh de clone).
func (c *Client) Project(ctx context.Context, id int) (*Project, error) {
	var p Project
	if err := c.get(ctx, fmt.Sprintf("/projects/%d", id), nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// MRNotes devolve os comentários (notas) de um MR, em ordem cronológica.
func (c *Client) MRNotes(ctx context.Context, projectID, iid int) ([]Note, error) {
	q := url.Values{"sort": {"asc"}, "order_by": {"created_at"}, "per_page": {"50"}}
	var notes []Note
	path := fmt.Sprintf("/projects/%d/merge_requests/%d/notes", projectID, iid)
	if err := c.get(ctx, path, q, &notes); err != nil {
		return nil, err
	}
	return notes, nil
}

func (c *Client) Todos(ctx context.Context) ([]Todo, error) {
	q := url.Values{"state": {"pending"}, "per_page": {"50"}}
	var todos []Todo
	if err := c.get(ctx, "/todos", q, &todos); err != nil {
		return nil, err
	}
	return todos, nil
}

// PeerMRs são os MRs de outro usuário desde o início do mês anterior, para
// comparar o desempenho com o dele.
type PeerMRs struct {
	Created []MR // criados no período, em qualquer estado
	Merged  []MR // mergeados (atualizados) no período
}

// PeerFetch busca os MRs criados e mergeados por username desde o início do
// mês anterior — o mesmo recorte de Fetch, visto pelo token do usuário.
func (c *Client) PeerFetch(ctx context.Context, username string) (*PeerMRs, error) {
	since := prevMonthStart(time.Now()).Format(time.RFC3339)
	created, err := c.listMRs(ctx, url.Values{"scope": {"all"}, "author_username": {username}, "created_after": {since}})
	if err != nil {
		return nil, err
	}
	merged, err := c.listMRs(ctx, url.Values{"scope": {"all"}, "author_username": {username}, "state": {"merged"}, "updated_after": {since}})
	if err != nil {
		return nil, err
	}
	return &PeerMRs{Created: created, Merged: merged}, nil
}

// prevMonthStart é o início (00:00) do mês anterior ao de t.
func prevMonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)
}

func (c *Client) Fetch(ctx context.Context) (*Summary, error) {
	if c.base == "" || c.token == "" {
		return nil, fmt.Errorf("GitLab não configurado — defina url e token em %s", "~/.config/wmonit/config.toml")
	}
	var me user
	if err := c.get(ctx, "/user", nil, &me); err != nil {
		return nil, err
	}

	s := &Summary{Username: me.Username}
	since := prevMonthStart(time.Now()).Format(time.RFC3339)

	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	setErr := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}

	wg.Add(5)
	go func() {
		defer wg.Done()
		mrs, err := c.listMRs(ctx, url.Values{"scope": {"created_by_me"}, "state": {"opened"}})
		setErr(err)
		s.OpenMRs = mrs
	}()
	go func() {
		defer wg.Done()
		mrs, err := c.listMRs(ctx, url.Values{
			"scope":         {"created_by_me"},
			"state":         {"merged"},
			"updated_after": {since},
		})
		setErr(err)
		s.Merged = mrs
	}()
	go func() {
		defer wg.Done()
		mrs, err := c.listMRs(ctx, url.Values{
			"scope":         {"created_by_me"},
			"state":         {"closed"},
			"updated_after": {since},
		})
		setErr(err)
		s.Closed = mrs
	}()
	go func() {
		defer wg.Done()
		mrs, err := c.listMRs(ctx, url.Values{
			"scope":       {"all"},
			"state":       {"opened"},
			"reviewer_id": {fmt.Sprint(me.ID)},
		})
		setErr(err)
		s.ReviewPending = mrs
	}()
	go func() {
		defer wg.Done()
		s.Todos, _ = c.Todos(ctx)
	}()
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	sort.SliceStable(s.ReviewPending, func(i, j int) bool {
		return s.ReviewPending[i].UpdatedAt.Before(s.ReviewPending[j].UpdatedAt)
	})

	return s, nil
}
