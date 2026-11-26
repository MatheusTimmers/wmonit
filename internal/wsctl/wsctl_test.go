package wsctl

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/timmers/wmonit/internal/session"
)

func TestResolve(t *testing.T) {
	ss := []session.Session{
		{ID: "a", Label: "backoffice-2370", Key: "backoffice!2370", Worktree: `C:\wt\backoffice-2370`, Repo: `C:\Fontes\backoffice`, Workspace: "w1", Status: session.StatusActive},
		{ID: "b", Label: "rot-93428", Key: "ROT-93428", Worktree: `C:\wt\rot-93428`, Repo: `C:\Fontes\hades`, Workspace: "w2", Status: session.StatusActive},
		{ID: "c", Label: "rot-1", Key: "ROT-1", Status: session.StatusCompleted},
	}
	cases := []struct {
		name, target, ws, cwd, want string
	}{
		{"label", "BACKOFFICE-2370", "", "", "a"},
		{"key", "rot-93428", "", "", "b"},
		{"workspace", "", "w2", `C:\wt\backoffice-2370`, "b"},
		{"cwd", "", "", `C:\wt\rot-93428\source\x`, "b"},
		{"cwd case", "", "", `c:\WT\backoffice-2370`, "a"},
	}
	for _, c := range cases {
		got, err := Resolve(ss, c.target, c.ws, c.cwd)
		if err != nil || got.ID != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, got.ID, err, c.want)
		}
	}
	if _, err := Resolve(ss, "ROT-1", "", ""); err == nil {
		t.Error("sessão finalizada não deveria resolver")
	}
	if _, err := Resolve(ss, "", "", `C:\wt\rot-934280`); err == nil {
		t.Error("prefixo sem separador não é a mesma pasta")
	}
}

func TestForURL(t *testing.T) {
	ss := []session.Session{
		{ID: "a", Kind: session.KindMR, Key: "backoffice!2370", URL: "https://gl/Roteamento/backoffice/-/merge_requests/2370", Status: session.StatusActive},
		{ID: "b", Kind: session.KindIssue, Key: "ROT-93427", Status: session.StatusActive},
		{ID: "c", Kind: session.KindIssue, Key: "ROT-1", Status: session.StatusCompleted},
	}
	refs := map[string]string{"b": "hades!10172"}
	cases := []struct{ link, want string }{
		{"https://gl/Roteamento/backoffice/-/merge_requests/2370/", "a"},
		{"https://jira/browse/ROT-93427", "b"},
		{"https://gl/Roteamento/hades/-/merge_requests/10172", "b"},
		{"https://jira/browse/ROT-1", ""},
		{"https://gl/Roteamento/hades/-/merge_requests/1", ""},
	}
	for _, c := range cases {
		s, ok := ForURL(ss, c.link, refs)
		if ok != (c.want != "") || s.ID != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.link, s.ID, ok, c.want)
		}
	}
}

// Find e ForURL levam também à tarefa adormecida e à arquivada (o open as
// reabre); a removida ou concluída não volta.
func TestFindReopenable(t *testing.T) {
	ss := []session.Session{
		{ID: "a", Key: "ROT-93616", Label: "rot-93616", Status: session.StatusActive},
		{ID: "b", Key: "ROT-91683", Label: "rot-91683", Status: session.StatusArchived},
		{ID: "c", Key: "ROT-1", Label: "rot-1", Status: session.StatusCompleted},
	}
	for target, want := range map[string]string{"ROT-93616": "a", "rot-91683": "b"} {
		if s, err := Find(ss, target); err != nil || s.ID != want {
			t.Errorf("Find(%s) = %q, %v; want %q", target, s.ID, err, want)
		}
	}
	if _, err := Find(ss, "ROT-1"); err == nil {
		t.Error("tarefa concluída não deveria voltar")
	}
	if s, ok := ForURL(ss, "https://jira/browse/ROT-91683", nil); !ok || s.ID != "b" {
		t.Errorf("ForURL arquivada = %q, %v", s.ID, ok)
	}
	if _, err := Resolve(ss, "rot-91683", "", ""); err == nil {
		t.Error("Resolve (sleep/remove/ship) continua só com as ativas")
	}
}

func TestOrderRoundTrip(t *testing.T) {
	dir := t.TempDir()
	o := Order{ID: "1", Action: ActSleep, Session: "a", Asked: time.Now()}
	if err := Put(dir, o); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		got := Take(dir, time.Minute)
		if len(got) != 1 || got[0].Session != "a" {
			t.Errorf("Take = %+v", got)
		}
		_ = Done(dir, "1", Result{Info: "ok"})
	}()
	r, err := Wait(dir, "1", 2*time.Second, 5*time.Second)
	if err != nil || r.Info != "ok" {
		t.Fatalf("Wait = %+v, %v", r, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Errorf("sobrou %v", left)
	}
}

func TestWaitNoHub(t *testing.T) {
	dir := t.TempDir()
	if err := Put(dir, Order{ID: "2", Asked: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := Wait(dir, "2", 300*time.Millisecond, time.Second); !errors.Is(err, ErrNoHub) {
		t.Fatalf("err = %v, want ErrNoHub", err)
	}
	if got := Take(dir, time.Minute); len(got) != 0 {
		t.Errorf("pedido não pego deveria ter sido retirado: %+v", got)
	}
}

func TestTakeDropsStale(t *testing.T) {
	dir := t.TempDir()
	_ = Put(dir, Order{ID: "3", Asked: time.Now().Add(-time.Hour)})
	if got := Take(dir, time.Minute); len(got) != 0 {
		t.Errorf("pedido velho executado: %+v", got)
	}
}
