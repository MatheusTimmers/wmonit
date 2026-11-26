// Package notas guarda as anotações de cada tarefa (o que foi feito, o que
// foi decidido, o que falta) num SQLite do data dir: sobrevivem ao fim do
// workspace, voltam no contexto do Claude quando a tarefa é reaberta e são
// pesquisáveis entre tarefas. A chave é sempre a task do Jira; nota gravada
// só com o MR é ligada à task quando a ligação aparece.
package notas

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/timmers/wmonit/internal/session"

	_ "modernc.org/sqlite"
)

const (
	dbFile = "notas.db"
	// maxRead limita o que entra no contexto do Claude.
	maxRead = 6000
	tsFmt   = "2006-01-02 15:04:05"
)

// Kinds são os tipos de nota. Estado, plano, decisão e premissa ficam no
// contexto mesmo quando as notas passam do limite; o estado é um só por
// tarefa (o novo substitui o anterior) e vem antes das demais.
var Kinds = []string{"estado", "plano", "decisao", "premissa", "commit", "bloqueio", "falta", "revisao", "nota"}

const kindEstado = "estado"

func pinned(kind string) bool {
	return kind == kindEstado || kind == "plano" || kind == "decisao" || kind == "premissa"
}

type Note struct {
	ID       int64
	At       time.Time
	Task     string
	Service  string
	MR       string
	Branch   string
	Kind     string
	Text     string
	Replaces int64
	// ReplacedBy é preenchido na leitura: a nota que tornou esta obsoleta.
	ReplacedBy int64
}

const schema = `
CREATE TABLE IF NOT EXISTS notes(
  id INTEGER PRIMARY KEY,
  at TEXT NOT NULL,
  task TEXT, service TEXT, mr TEXT, branch TEXT,
  kind TEXT NOT NULL,
  text TEXT NOT NULL,
  replaces INTEGER REFERENCES notes(id)
);
CREATE INDEX IF NOT EXISTS notes_task ON notes(task);
CREATE INDEX IF NOT EXISTS notes_mr ON notes(mr);
CREATE INDEX IF NOT EXISTS notes_replaces ON notes(replaces);
CREATE VIRTUAL TABLE IF NOT EXISTS notes_fts USING fts5(
  text, content='notes', content_rowid='id',
  tokenize="trigram remove_diacritics 1"
);
CREATE TRIGGER IF NOT EXISTS notes_ai AFTER INSERT ON notes BEGIN
  INSERT INTO notes_fts(rowid, text) VALUES (new.id, new.text);
END;
`

func open(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(filepath.Join(dataDir, dbFile)) +
		"?_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// vários processos (wmonit, um MCP por conversa) gravam no mesmo arquivo:
	// o busy_timeout faz um esperar o outro, e a transação já nasce com a
	// trava de escrita — subir de leitura para escrita no WAL falha na hora
	// em vez de esperar
	db.SetMaxOpenConns(1)
	if err := initSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("notas: %w", err)
	}
	ensureWAL(db)
	return db, nil
}

const schemaVersion = 1

// initSchema cria as tabelas uma vez só (user_version marca); quem abre
// depois só lê a versão, sem DDL disputando a trava.
func initSchema(db *sql.DB) error {
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v >= schemaVersion {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v >= schemaVersion {
		return nil
	}
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// ensureWAL liga o modo WAL (leitura não espera escrita). Ele fica gravado
// no arquivo; trocar pode falhar com outra conexão aberta — aí a próxima
// abertura tenta de novo, e até lá o banco funciona no modo padrão.
func ensureWAL(db *sql.DB) {
	var mode string
	if db.QueryRow(`PRAGMA journal_mode`).Scan(&mode) == nil && mode != "wal" {
		_, _ = db.Exec(`PRAGMA journal_mode = WAL`)
	}
}

// Key identifica a tarefa: a issue do Jira; sem ela, o MR; sem os dois, a
// chave da sessão.
func Key(s session.Session) string {
	if k := s.IssueKey(); k != "" {
		return k
	}
	if r := s.MRRef(); r != "" {
		return r
	}
	return s.Key
}

// FromSession devolve a nota com a tarefa, o serviço, o MR e a branch da sessão.
func FromSession(s session.Session) Note {
	n := Note{Task: s.IssueKey(), MR: s.MRRef(), Branch: s.Branch, Service: s.Service}
	if n.Task == "" && n.MR == "" {
		n.Task = s.Key
	}
	return n
}

func validKind(k string) bool {
	for _, v := range Kinds {
		if v == k {
			return true
		}
	}
	return false
}

// Append grava a nota e devolve o id. Nota com task e MR liga à task as
// notas que só tinham o MR.
func Append(dataDir string, n Note) (int64, error) {
	n.Text = strings.TrimSpace(n.Text)
	if n.Text == "" {
		return 0, errors.New("nota vazia")
	}
	if n.Task == "" && n.MR == "" {
		return 0, errors.New("nota sem tarefa nem MR")
	}
	if n.Kind == "" {
		n.Kind = "nota"
	}
	if !validKind(n.Kind) {
		return 0, fmt.Errorf("tipo %q inválido (use %s)", n.Kind, strings.Join(Kinds, ", "))
	}
	if n.At.IsZero() {
		n.At = time.Now()
	}
	db, err := open(dataDir)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if n.Task != "" && n.MR != "" {
		if _, err := tx.Exec(`UPDATE notes SET task = ? WHERE task IS NULL AND mr = ?`, n.Task, n.MR); err != nil {
			return 0, err
		}
	}
	if n.Replaces != 0 {
		var task, mr sql.NullString
		err := tx.QueryRow(`SELECT task, mr FROM notes WHERE id = ?`, n.Replaces).Scan(&task, &mr)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("nota #%d não existe", n.Replaces)
		}
		if err != nil {
			return 0, err
		}
		if !(n.Task != "" && task.String == n.Task || n.MR != "" && mr.String == n.MR) {
			return 0, fmt.Errorf("nota #%d é de outra tarefa", n.Replaces)
		}
	} else if n.Kind == kindEstado {
		if n.Replaces, err = currentEstado(tx, n); err != nil {
			return 0, err
		}
	}
	res, err := tx.Exec(`INSERT INTO notes(at, task, service, mr, branch, kind, text, replaces) VALUES(?,?,?,?,?,?,?,?)`,
		n.At.Format(tsFmt), null(n.Task), null(n.Service), null(n.MR), null(n.Branch), n.Kind, n.Text, nullID(n.Replaces))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// currentEstado devolve o estado vigente da tarefa (0 = nenhum), que o
// estado novo substitui.
func currentEstado(tx *sql.Tx, n Note) (int64, error) {
	where, key := `n.task = ?`, n.Task
	if key == "" {
		where, key = `n.task IS NULL AND n.mr = ?`, n.MR
	}
	var id int64
	err := tx.QueryRow(`SELECT n.id FROM notes n WHERE n.kind = ? AND `+where+
		` AND NOT EXISTS (SELECT 1 FROM notes r WHERE r.replaces = n.id) ORDER BY n.id DESC LIMIT 1`, kindEstado, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

const cols = `n.id, n.at, coalesce(n.task,''), coalesce(n.service,''), coalesce(n.mr,''), coalesce(n.branch,''), n.kind, n.text, coalesce(n.replaces,0),
  coalesce((SELECT max(r.id) FROM notes r WHERE r.replaces = n.id), 0)`

func scanNote(sc interface{ Scan(...any) error }, extra ...any) (Note, error) {
	var n Note
	var at string
	dest := append([]any{&n.ID, &at, &n.Task, &n.Service, &n.MR, &n.Branch, &n.Kind, &n.Text, &n.Replaces, &n.ReplacedBy}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return n, err
	}
	n.At, _ = time.ParseInLocation(tsFmt, at, time.Local)
	return n, nil
}

// List devolve as notas da tarefa em ordem de gravação. A chave pode ser a
// task ou um MR: o MR ligado a uma task traz as notas da task inteira.
func List(dataDir, key string) ([]Note, error) {
	if key == "" {
		return nil, nil
	}
	db, err := open(dataDir)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	task := key
	var linked string
	if db.QueryRow(`SELECT task FROM notes WHERE mr = ? AND task IS NOT NULL LIMIT 1`, key).Scan(&linked) == nil {
		task = linked
	}
	rows, err := db.Query(`SELECT `+cols+` FROM notes n WHERE n.task = ? OR (n.task IS NULL AND n.mr = ?) ORDER BY n.id`, task, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Line formata a nota numa linha compacta para o Claude.
func Line(n Note) string {
	var b strings.Builder
	fmt.Fprintf(&b, "#%d %s [%s", n.ID, n.At.Format("02/01/2006 15:04"), n.Kind)
	if n.MR != "" {
		b.WriteString(" · " + n.MR)
	}
	b.WriteString("]")
	if n.Replaces != 0 {
		fmt.Fprintf(&b, " (substitui #%d)", n.Replaces)
	}
	b.WriteString(" " + n.Text)
	return b.String()
}

// Read devolve as notas vigentes da tarefa para o contexto do Claude: as
// substituídas saem; passando do limite, plano e decisões ficam e as demais
// entram das mais novas para as mais velhas. all = sem limite.
func Read(dataDir, key string, all bool) string {
	if all {
		return ReadUpTo(dataDir, key, 0)
	}
	return ReadUpTo(dataDir, key, maxRead)
}

// ReadUpTo é o Read com limite próprio em caracteres (0 = sem limite).
func ReadUpTo(dataDir, key string, limit int) string {
	list, err := List(dataDir, key)
	if err != nil || len(list) == 0 {
		return ""
	}
	var live []Note
	for _, n := range list {
		if n.ReplacedBy == 0 {
			live = append(live, n)
		}
	}
	keep, omitted := live, 0
	if limit > 0 {
		keep, omitted = budget(live, limit)
	}
	var b strings.Builder
	if omitted > 0 {
		fmt.Fprintf(&b, "(%d nota(s) antiga(s) omitida(s); wmonit_notes com all=true traz todas)\n", omitted)
	}
	for _, first := range []bool{true, false} {
		for _, n := range keep {
			if (n.Kind == kindEstado) == first {
				b.WriteString(Line(n) + "\n")
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func budget(live []Note, limit int) ([]Note, int) {
	size := func(n Note) int { return len(Line(n)) + 1 }
	total := 0
	for _, n := range live {
		total += size(n)
	}
	if total <= limit {
		return live, 0
	}
	chosen := map[int64]bool{}
	used := 0
	for _, wantPinned := range []bool{true, false} {
		for i := len(live) - 1; i >= 0; i-- {
			n := live[i]
			if pinned(n.Kind) != wantPinned || used+size(n) > limit {
				continue
			}
			chosen[n.ID] = true
			used += size(n)
		}
	}
	var out []Note
	for _, n := range live {
		if chosen[n.ID] {
			out = append(out, n)
		}
	}
	return out, len(live) - len(out)
}

// Counts devolve quantas notas cada tarefa tem.
func Counts(dataDir string) map[string]int {
	out := map[string]int{}
	db, err := open(dataDir)
	if err != nil {
		return out
	}
	defer db.Close()
	rows, err := db.Query(`SELECT coalesce(task, mr), count(*) FROM notes GROUP BY 1`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) == nil {
			out[k] = n
		}
	}
	return out
}

// Estados devolve o texto da nota estado vigente de cada tarefa, pela chave
// (task; sem ela, o MR).
func Estados(dataDir string) map[string]string {
	out := map[string]string{}
	db, err := open(dataDir)
	if err != nil {
		return out
	}
	defer db.Close()
	rows, err := db.Query(`SELECT coalesce(n.task, n.mr), n.text FROM notes n WHERE n.kind = ?
  AND NOT EXISTS (SELECT 1 FROM notes r WHERE r.replaces = n.id) ORDER BY n.id`, kindEstado)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, t string
		if rows.Scan(&k, &t) == nil {
			out[k] = t
		}
	}
	return out
}

// OfDay devolve o texto das notas da tarefa gravadas no dia.
func OfDay(dataDir, key string, day time.Time) []string {
	list, err := List(dataDir, key)
	if err != nil {
		return nil
	}
	y, m, d := day.Date()
	var out []string
	for _, n := range list {
		if ny, nm, nd := n.At.Date(); ny == y && nm == m && nd == d {
			out = append(out, n.Text)
		}
	}
	return out
}

type Query struct {
	Text    string
	Task    string
	Service string
	Kind    string
	Limit   int
}

// Hit é uma nota achada na pesquisa, com o trecho onde a busca casou.
type Hit struct {
	Note
	Snippet string
}

// matchExpr monta a expressão do FTS5: cada termo entre aspas (o hífen de
// ROT-123 seria operador) e só termos com 3+ caracteres (o trigrama não acha
// menos).
func matchExpr(text string) (expr string, dropped []string) {
	var terms []string
	for _, t := range strings.Fields(text) {
		if utf8.RuneCountInString(t) < 3 {
			dropped = append(dropped, t)
			continue
		}
		terms = append(terms, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
	}
	return strings.Join(terms, " "), dropped
}

// Search pesquisa as notas de todas as tarefas: com texto, ordena por
// relevância; só com filtros, traz as mais novas. dropped são os termos
// curtos demais, ignorados.
func Search(dataDir string, q Query) (hits []Hit, dropped []string, err error) {
	expr, dropped := matchExpr(q.Text)
	if expr == "" && q.Task == "" && q.Service == "" && q.Kind == "" {
		return nil, dropped, errors.New("informe um termo de 3+ caracteres ou um filtro (task, service, kind)")
	}
	if q.Limit <= 0 || q.Limit > 50 {
		q.Limit = 10
	}
	db, err := open(dataDir)
	if err != nil {
		return nil, dropped, err
	}
	defer db.Close()
	var where []string
	var args []any
	from, sel, order := `notes n`, cols+`, ''`, `n.id DESC`
	if expr != "" {
		from = `notes_fts JOIN notes n ON n.id = notes_fts.rowid`
		sel = cols + `, snippet(notes_fts, 0, '[', ']', '…', 64)`
		where = append(where, `notes_fts MATCH ?`)
		args = append(args, expr)
		order = `bm25(notes_fts)`
	}
	if q.Task != "" {
		where = append(where, `(n.task = ? OR n.mr = ?)`)
		args = append(args, q.Task, q.Task)
	}
	if q.Service != "" {
		where = append(where, `n.service = ?`)
		args = append(args, q.Service)
	}
	if q.Kind != "" {
		where = append(where, `n.kind = ?`)
		args = append(args, q.Kind)
	}
	query := `SELECT ` + sel + ` FROM ` + from
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	query += ` ORDER BY ` + order + ` LIMIT ?`
	args = append(args, q.Limit)
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, dropped, err
	}
	defer rows.Close()
	for rows.Next() {
		var h Hit
		if h.Note, err = scanNote(rows, &h.Snippet); err != nil {
			return nil, dropped, err
		}
		hits = append(hits, h)
	}
	return hits, dropped, rows.Err()
}

// HitLine formata o resultado da pesquisa numa linha compacta.
func HitLine(h Hit) string {
	text := h.Snippet
	if text == "" {
		text = h.Text
	}
	text = strings.Join(strings.Fields(text), " ")
	key := h.Task
	if key == "" {
		key = h.MR
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#%d %s %s [%s", h.ID, key, h.At.Format("02/01/2006"), h.Kind)
	if h.Service != "" {
		b.WriteString(" · " + h.Service)
	}
	b.WriteString("]")
	if h.ReplacedBy != 0 {
		fmt.Fprintf(&b, " (substituída por #%d)", h.ReplacedBy)
	}
	return b.String() + " " + text
}

// Migrate importa as notas do formato antigo (um .md por chave em
// <dataDir>/notas). Repetir não duplica: nota igual (hora, chave e texto) é
// pulada — serve para pegar o que o wmonit antigo gravou depois da primeira
// importação. task resolve o MR ("backoffice!2370") para a task; service
// resolve a task para o serviço.
func Migrate(dataDir string, task func(mr string) string, service func(task string) string) (imported, skipped int, err error) {
	files, err := filepath.Glob(filepath.Join(dataDir, "notas", "*.md"))
	if err != nil {
		return 0, 0, err
	}
	sort.Strings(files)
	var notes []Note
	for _, f := range files {
		key := strings.TrimSuffix(filepath.Base(f), ".md")
		base := Note{Kind: "nota"}
		if session.IsJiraKey(key) {
			base.Task = key
		} else if i := strings.LastIndex(key, "-"); i > 0 {
			base.MR = key[:i] + "!" + key[i+1:]
			base.Service = key[:i]
			base.Task = task(base.MR)
		} else {
			base.Task = key
		}
		if base.Service == "" && base.Task != "" {
			base.Service = service(base.Task)
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return 0, 0, err
		}
		for _, part := range strings.Split("\n"+string(data), "\n## ") {
			head, body, _ := strings.Cut(part, "\n")
			body = strings.TrimSpace(body)
			at, err := time.ParseInLocation("02/01/2006 15:04", strings.TrimSpace(head), time.Local)
			if err != nil || body == "" {
				continue
			}
			n := base
			n.At, n.Text = at, body
			notes = append(notes, n)
		}
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].At.Before(notes[j].At) })
	db, err := open(dataDir)
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	for _, n := range notes {
		var one int
		err := tx.QueryRow(`SELECT 1 FROM notes WHERE at = ? AND text = ? AND (task = ? OR mr = ?)`,
			n.At.Format(tsFmt), n.Text, n.Task, n.MR).Scan(&one)
		if err == nil {
			skipped++
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, 0, err
		}
		if _, err := tx.Exec(`INSERT INTO notes(at, task, service, mr, kind, text) VALUES(?,?,?,?,?,?)`,
			n.At.Format(tsFmt), null(n.Task), null(n.Service), null(n.MR), n.Kind, n.Text); err != nil {
			return 0, 0, err
		}
		imported++
	}
	return imported, skipped, tx.Commit()
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
