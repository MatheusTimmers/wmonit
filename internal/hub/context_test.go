package hub

import (
	"testing"

	"github.com/timmers/wmonit/internal/gitlab"
	"github.com/timmers/wmonit/internal/session"
)

// Tarefa com MRs em vários repos: cada workspace fica com o MR do próprio repo,
// nunca com o de outro repo da mesma tarefa.
func TestFindMRMultiRepo(t *testing.T) {
	mr := func(full string) gitlab.MR {
		m := gitlab.MR{Title: "Rename #ROT-1"}
		m.References.Full = full
		return m
	}
	mrs := []gitlab.MR{mr("g/backoffice!2379"), mr("g/fixserver!692")}

	cases := []struct {
		name string
		sess session.Session
		want string
	}{
		{"MR presente", session.Session{Kind: session.KindMR, Key: "fixserver!692", Issue: "ROT-1"}, "fixserver!692"},
		{"MR de outro repo", session.Session{Kind: session.KindMR, Key: "ares!1654", Issue: "ROT-1", Service: "ares"}, ""},
		{"issue no repo", session.Session{Kind: session.KindIssue, Key: "ROT-1", Service: "fixserver"}, "fixserver!692"},
		{"issue em repo sem MR", session.Session{Kind: session.KindIssue, Key: "ROT-1", Service: "caronte"}, ""},
		{"issue sem repo", session.Session{Kind: session.KindIssue, Key: "ROT-1"}, "backoffice!2379"},
	}
	for _, c := range cases {
		got := ""
		if m := FindMR(c.sess, mrs); m != nil {
			got = m.ShortRef()
		}
		if got != c.want {
			t.Errorf("%s: FindMR = %q, esperado %q", c.name, got, c.want)
		}
	}
}
