package gitlab

import (
	"slices"
	"testing"
)

func TestChanges(t *testing.T) {
	prev := &MRStatus{State: "opened", SHA: "a", UserNotesCount: 3, BlockingDiscussionsResolved: true, ApprovalsLeft: 1}
	if got := Changes(nil, prev); got != nil {
		t.Fatalf("primeira leitura não muda nada: %v", got)
	}
	if got := Changes(prev, prev); len(got) != 0 {
		t.Fatalf("mesmo status: %v", got)
	}
	cur := *prev
	cur.SHA, cur.UserNotesCount, cur.BlockingDiscussionsResolved, cur.ApprovalsLeft = "b", 5, false, 0
	want := []string{"novo commit", "2 comentário(s) novo(s)", "threads abertas", "aprovado"}
	if got := Changes(prev, &cur); !slices.Equal(got, want) {
		t.Fatalf("Changes = %v, quer %v", got, want)
	}
}
