package atencao

import (
	"testing"
	"time"
)

func TestPutListTopClear(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for _, e := range []Entry{
		{Session: "a", Kind: KindFim, Text: "terminei", At: now.Add(-3 * time.Minute)},
		{Session: "a", Kind: KindMR, Text: "a!1: thread nova", At: now.Add(-2 * time.Minute)},
		{Session: "b", Kind: KindPedido, Text: "posso rodar?", At: now.Add(-time.Minute)},
		{Session: "c", Kind: KindFim, Text: "velho", At: now.Add(-72 * time.Hour)},
	} {
		if err := Put(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	list := List(dir)
	if len(list) != 3 {
		t.Fatalf("vencido não saiu: %+v", list)
	}
	if top, _ := Top(list, "a"); top.Kind != KindMR {
		t.Errorf("mais urgente de a = %+v, quer mr", top)
	}
	Clear(dir, "a", KindMR)
	if top, _ := Top(List(dir), "a"); top.Kind != KindFim {
		t.Errorf("depois de limpar o mr = %+v", top)
	}
	Clear(dir, "a")
	if _, ok := Top(List(dir), "a"); ok {
		t.Error("Clear sem tipos deveria apagar tudo de a")
	}
}

func TestLine(t *testing.T) {
	// última linha não vazia, sem negrito nem código
	if got := Line("Pronto.\n\n**Resumo:** troquei o `parser`\n\n", 100); got != "Resumo: troquei o parser" {
		t.Errorf("linha = %q", got)
	}
	if Line("", 10) != "" {
		t.Error("texto vazio")
	}
	if l := Line("abcdefghijklmnop", 5); l != "abcd…" {
		t.Errorf("corte = %q", l)
	}
}
