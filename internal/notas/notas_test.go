package notas

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmers/wmonit/internal/session"
)

func mustAppend(t *testing.T, dir string, n Note) int64 {
	t.Helper()
	id, err := Append(dir, n)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAppendReadOfDay(t *testing.T) {
	dir := t.TempDir()
	n := FromSession(session.Session{Key: "ROT-1", Issue: "ROT-1", Service: "hades"})
	n.Kind, n.Text = "plano", "trocar o parser"
	mustAppend(t, dir, n)
	n.Kind, n.Text = "commit", "commit feito\nfalta o header"
	mustAppend(t, dir, n)
	n.Text = "  "
	if _, err := Append(dir, n); err == nil {
		t.Error("nota vazia deveria falhar")
	}
	n.Kind, n.Text = "xpto", "x"
	if _, err := Append(dir, n); err == nil {
		t.Error("tipo inválido deveria falhar")
	}
	all := Read(dir, "ROT-1", false)
	if !strings.Contains(all, "[plano] trocar o parser") || !strings.Contains(all, "falta o header") {
		t.Errorf("Read = %q", all)
	}
	day := OfDay(dir, "ROT-1", time.Now())
	if len(day) != 2 || day[1] != "commit feito\nfalta o header" {
		t.Errorf("OfDay = %q", day)
	}
	if len(OfDay(dir, "ROT-1", time.Now().AddDate(0, 0, -1))) != 0 {
		t.Error("ontem não tem notas")
	}
}

// Revisão de MR consolida pela task; a nota guarda o MR.
func TestKeyByTask(t *testing.T) {
	a := session.Session{Key: "fixserver!692", Kind: session.KindMR, Mode: session.ModeReview, Issue: "ROT-93315"}
	b := session.Session{Key: "backoffice!2379", Kind: session.KindMR, Mode: session.ModeReview, Issue: "ROT-93315"}
	if Key(a) != "ROT-93315" || Key(b) != "ROT-93315" {
		t.Errorf("Key = %q, %q", Key(a), Key(b))
	}
	if k := Key(session.Session{Key: "svc!5", Kind: session.KindMR}); k != "svc!5" {
		t.Errorf("MR sem issue fica no MR: %q", k)
	}
}

// Nota gravada só com o MR passa para a task quando a ligação aparece, e o
// MR ligado traz as notas da task inteira.
func TestLinkMRToTask(t *testing.T) {
	dir := t.TempDir()
	mustAppend(t, dir, Note{MR: "hades!10", Text: "antes da ligação"})
	if got := Read(dir, "hades!10", false); !strings.Contains(got, "antes da ligação") {
		t.Fatalf("MR sem task: %q", got)
	}
	mustAppend(t, dir, Note{Task: "ROT-2", MR: "hades!10", Text: "depois"})
	mustAppend(t, dir, Note{Task: "ROT-2", MR: "backoffice!7", Text: "outro repo"})
	for _, key := range []string{"ROT-2", "hades!10", "backoffice!7"} {
		got := Read(dir, key, false)
		if !strings.Contains(got, "antes da ligação") || !strings.Contains(got, "outro repo") {
			t.Errorf("Read(%s) = %q", key, got)
		}
	}
}

func TestReplaces(t *testing.T) {
	dir := t.TempDir()
	old := mustAppend(t, dir, Note{Task: "ROT-3", Kind: "decisao", Text: "usar flag de guarda"})
	mustAppend(t, dir, Note{Task: "ROT-3", Kind: "decisao", Text: "guarda removida", Replaces: old})
	got := Read(dir, "ROT-3", false)
	if strings.Contains(got, "usar flag de guarda") || !strings.Contains(got, "guarda removida") {
		t.Errorf("Read = %q", got)
	}
	if _, err := Append(dir, Note{Task: "ROT-4", Text: "x", Replaces: old}); err == nil {
		t.Error("substituir nota de outra tarefa deveria falhar")
	}
	if _, err := Append(dir, Note{Task: "ROT-3", Text: "x", Replaces: 999}); err == nil {
		t.Error("substituir nota inexistente deveria falhar")
	}
	hits, _, err := Search(dir, Query{Text: "guarda"})
	if err != nil || len(hits) != 2 {
		t.Fatalf("Search = %v, %v", hits, err)
	}
	var marked bool
	for _, h := range hits {
		marked = marked || strings.Contains(HitLine(h), "substituída por")
	}
	if !marked {
		t.Error("a pesquisa deveria marcar a nota substituída")
	}
}

// Passando do limite, plano e decisões ficam e as notas comuns mais velhas saem.
func TestBudgetKeepsPinned(t *testing.T) {
	dir := t.TempDir()
	mustAppend(t, dir, Note{Task: "ROT-5", Kind: "plano", Text: "PLANO-INICIAL"})
	filler := strings.Repeat("x", 500)
	for i := 0; i < 20; i++ {
		mustAppend(t, dir, Note{Task: "ROT-5", Kind: "commit", Text: filler})
	}
	mustAppend(t, dir, Note{Task: "ROT-5", Kind: "falta", Text: "ULTIMA"})
	got := Read(dir, "ROT-5", false)
	if len(got) > maxRead+200 {
		t.Errorf("Read passou do limite: %d", len(got))
	}
	if !strings.Contains(got, "PLANO-INICIAL") || !strings.Contains(got, "ULTIMA") || !strings.Contains(got, "omitida") {
		t.Errorf("Read = %q", got[:200])
	}
	if all := Read(dir, "ROT-5", true); strings.Count(all, filler) != 20 {
		t.Error("all=true deveria trazer todas")
	}
}

func TestSearch(t *testing.T) {
	dir := t.TempDir()
	mustAppend(t, dir, Note{Task: "ROT-6", Service: "backoffice", Kind: "decisao", Text: "TRetryQueues em unit separada; decisão do usuário"})
	mustAppend(t, dir, Note{Task: "ROT-7", Service: "hades", Text: "conflito com a ROT-93692 resolvido"})
	cases := []struct {
		q    Query
		want string
		n    int
	}{
		{Query{Text: "retryqueue"}, "ROT-6", 1},    // substring de identificador
		{Query{Text: "decisao"}, "ROT-6", 1},       // sem acento acha com acento
		{Query{Text: "ROT-93692"}, "ROT-7", 1},     // hífen não vira operador
		{Query{Service: "hades"}, "ROT-7", 1},      // só filtro
		{Query{Text: "AV unit"}, "ROT-6", 1},       // termo curto ignorado
		{Query{Text: "unit", Kind: "nota"}, "", 0}, // filtro por tipo
	}
	for _, c := range cases {
		hits, _, err := Search(dir, c.q)
		if err != nil {
			t.Fatalf("%+v: %v", c.q, err)
		}
		if len(hits) != c.n || c.n > 0 && hits[0].Task != c.want {
			t.Errorf("%+v: %v", c.q, hits)
		}
	}
	if _, dropped, err := Search(dir, Query{Text: "AV"}); err == nil || len(dropped) != 1 {
		t.Error("só termo curto deveria falhar e avisar o termo ignorado")
	}
}

func TestMigrate(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "notas")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(old, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ROT-8.md", "## 03/11/2026 11:02\nplano A\n\n## 04/11/2026 09:00\ncommit feito\n\n")
	write("backoffice-2370.md", "## 05/11/2026 10:00\nrevisão ok\n\n")
	task := func(mr string) string {
		if mr == "backoffice!2370" {
			return "ROT-9"
		}
		return ""
	}
	service := func(string) string { return "hades" }
	imp, skip, err := Migrate(dir, task, service)
	if err != nil || imp != 3 || skip != 0 {
		t.Fatalf("Migrate = %d, %d, %v", imp, skip, err)
	}
	write("ROT-8.md", "## 03/11/2026 11:02\nplano A\n\n## 04/11/2026 09:00\ncommit feito\n\n## 06/11/2026 08:00\nnova do exe antigo\n\n")
	if imp, skip, err = Migrate(dir, task, service); err != nil || imp != 1 || skip != 3 {
		t.Fatalf("2ª Migrate = %d, %d, %v", imp, skip, err)
	}
	list, _ := List(dir, "ROT-9")
	if len(list) != 1 || list[0].MR != "backoffice!2370" || list[0].Service != "backoffice" {
		t.Errorf("MR migrado = %+v", list)
	}
	if got := Read(dir, "ROT-8", false); !strings.Contains(got, "03/11/2026 11:02") || !strings.Contains(got, "nova do exe antigo") {
		t.Errorf("Read = %q", got)
	}
}

// Vários processos gravam ao mesmo tempo (wmonit + um MCP por conversa).
func TestConcurrentAppend(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				if _, err := Append(dir, Note{Task: "ROT-10", Text: "concorrente"}); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if list, _ := List(dir, "ROT-10"); len(list) != 200 {
		t.Errorf("gravadas %d de 200", len(list))
	}
	db, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var mode string
	if db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); mode != "wal" {
		t.Errorf("journal_mode = %q", mode)
	}
}

// O estado é um só por tarefa: o novo substitui o anterior sozinho e vem
// antes das demais notas na leitura.
func TestEstadoReplacesItselfAndComesFirst(t *testing.T) {
	dir := t.TempDir()
	mustAppend(t, dir, Note{Task: "ROT-7", Kind: "plano", Text: "trocar o parser"})
	first := mustAppend(t, dir, Note{Task: "ROT-7", Kind: "estado", Text: "parser trocado; falta header"})
	mustAppend(t, dir, Note{Task: "ROT-8", Kind: "estado", Text: "outra tarefa"})
	mustAppend(t, dir, Note{Task: "ROT-7", Kind: "premissa", Text: "fuso único (não verificada)"})
	second := mustAppend(t, dir, Note{Task: "ROT-7", Kind: "estado", Text: "header feito; falta review"})
	got := Read(dir, "ROT-7", false)
	if strings.Contains(got, "falta header") {
		t.Errorf("estado antigo deveria sair:\n%s", got)
	}
	if !strings.HasPrefix(got, "#"+strconv.FormatInt(second, 10)+" ") || !strings.Contains(got, "(substitui #"+strconv.FormatInt(first, 10)+")") {
		t.Errorf("estado novo deveria vir primeiro substituindo #%d:\n%s", first, got)
	}
	if !strings.Contains(Read(dir, "ROT-8", false), "outra tarefa") {
		t.Error("estado de outra tarefa não pode ser substituído")
	}
	if !pinned("premissa") || !pinned("estado") {
		t.Error("premissa e estado ficam no contexto")
	}
}
