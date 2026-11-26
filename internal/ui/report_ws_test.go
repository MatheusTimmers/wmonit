package ui

import "testing"

func TestWrapWords(t *testing.T) {
	got := wrapWords("um dois tres\nquatro cinco", 9)
	want := []string{"um dois", "tres", "quatro", "cinco"}
	if len(got) != len(want) {
		t.Fatalf("wrap = %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("wrap = %q", got)
		}
	}
}
