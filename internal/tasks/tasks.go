package tasks

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/timmers/wmonit/internal/paths"
	"github.com/timmers/wmonit/internal/store"
)

const (
	PriorityLow      = "low"
	PriorityMedium   = "medium"
	PriorityHigh     = "high"
	PriorityCritical = "critical"
)

type Task struct {
	Text     string `json:"text"`
	Due      string `json:"due,omitempty"`      // YYYY-MM-DD
	DueTime  string `json:"due_time,omitempty"` // HH:MM, hora do lembrete (opcional)
	Priority string `json:"priority,omitempty"` // low/medium/high/critical
	// Repeat: dia da semana em que a tarefa volta ("ter"); concluir agenda a
	// próxima ocorrência.
	Repeat  string     `json:"repeat,omitempty"`
	Done    bool       `json:"done"`
	Created time.Time  `json:"created"`
	DoneAt  *time.Time `json:"done_at,omitempty"` // quando foi concluída
}

func (t Task) Urgent() bool {
	return t.Priority == PriorityHigh || t.Priority == PriorityCritical
}

type Store struct {
	js    store.JSON[[]Task]
	Tasks []Task
}

func Load() (*Store, error) { return LoadFrom(paths.DataDir()) }

func LoadFrom(dir string) (*Store, error) {
	js := store.JSON[[]Task]{Path: filepath.Join(dir, "tasks.json")}
	tasks, err := js.Load()
	if err != nil {
		return nil, err
	}
	return &Store{js: js, Tasks: tasks}, nil
}

func (s *Store) Save() error { return s.js.Save(s.Tasks) }

// Add registra a tarefa. Devolve erro quando o vencimento digitado é
// claramente inválido (ver parseDue), para o chamador avisar em vez de
// gravar uma tarefa sem o horário que o usuário pediu.
func (s *Store) Add(input string) error {
	rest, priority := parsePriority(input)
	rest, repeat := parseWeekday(rest, time.Now())
	text, due, dueTime, err := parseDue(rest)
	if err != nil {
		return err
	}
	if due == "" {
		repeat = ""
	}
	s.Tasks = append(s.Tasks, Task{Text: text, Due: due, DueTime: dueTime, Priority: priority, Repeat: repeat, Created: time.Now()})
	return nil
}

// weekdays: nome (com e sem acento, pt e en) → dia; weekdayNames, o nome
// curto gravado em Repeat.
var weekdays = map[string]time.Weekday{
	"dom": time.Sunday, "domingo": time.Sunday, "sun": time.Sunday, "sunday": time.Sunday,
	"seg": time.Monday, "segunda": time.Monday, "mon": time.Monday, "monday": time.Monday,
	"ter": time.Tuesday, "terça": time.Tuesday, "terca": time.Tuesday, "tue": time.Tuesday, "tuesday": time.Tuesday,
	"qua": time.Wednesday, "quarta": time.Wednesday, "wed": time.Wednesday, "wednesday": time.Wednesday,
	"qui": time.Thursday, "quinta": time.Thursday, "thu": time.Thursday, "thursday": time.Thursday,
	"sex": time.Friday, "sexta": time.Friday, "fri": time.Friday, "friday": time.Friday,
	"sab": time.Saturday, "sáb": time.Saturday, "sábado": time.Saturday, "sabado": time.Saturday, "sat": time.Saturday, "saturday": time.Saturday,
}

var weekdayNames = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

// WeekdayLabel é o "toda terça" de uma tarefa que se repete.
func (t Task) WeekdayLabel() string {
	full := map[string]string{"dom": "todo domingo", "seg": "toda segunda", "ter": "toda terça", "qua": "toda quarta", "qui": "toda quinta", "sex": "toda sexta", "sáb": "todo sábado"}
	return full[t.Repeat]
}

// parseWeekday troca "@terça [HH:MM]" pela data da próxima terça e
// "@toda-terça [HH:MM]" (ou todo-, every-) também, devolvendo o dia para
// repetir. Hoje conta se o dia bate e a hora ainda não passou.
func parseWeekday(input string, now time.Time) (string, string) {
	idx := strings.LastIndex(input, "@")
	if idx < 0 {
		return input, ""
	}
	fields := strings.Fields(input[idx+1:])
	if len(fields) == 0 || len(fields) > 2 {
		return input, ""
	}
	name := strings.ToLower(fields[0])
	repeat := false
	for _, p := range []string{"toda-", "todo-", "every-"} {
		if strings.HasPrefix(name, p) {
			name, repeat = strings.TrimPrefix(name, p), true
		}
	}
	wd, ok := weekdays[name]
	if !ok {
		return input, ""
	}
	hm := ""
	if len(fields) == 2 {
		hm = fields[1]
	}
	date := nextWeekday(now, wd, hm)
	out := strings.TrimSpace(input[:idx]) + " @" + date.Format("2006-01-02")
	if hm != "" {
		out += " " + hm
	}
	if !repeat {
		return out, ""
	}
	return out, weekdayNames[wd]
}

// nextWeekday é o próximo dia wd a partir de hoje; hoje só se a hora (se
// houver) ainda não passou.
func nextWeekday(now time.Time, wd time.Weekday, hm string) time.Time {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	diff := (int(wd) - int(now.Weekday()) + 7) % 7
	if diff == 0 && hm != "" {
		if t, err := time.Parse("15:04", hm); err == nil && now.Hour()*60+now.Minute() >= t.Hour()*60+t.Minute() {
			diff = 7
		}
	}
	return day.AddDate(0, 0, diff)
}

// nextOccurrence é a data da ocorrência seguinte de uma tarefa que se repete:
// uma semana depois, pulando as que já passaram.
func nextOccurrence(t Task, now time.Time) string {
	due, err := time.ParseInLocation("2006-01-02", t.Due, now.Location())
	if err != nil {
		return ""
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	next := due.AddDate(0, 0, 7)
	for next.Before(today) {
		next = next.AddDate(0, 0, 7)
	}
	return next.Format("2006-01-02")
}

var priorityAliases = map[string]string{
	"critica":  PriorityCritical,
	"crítica":  PriorityCritical,
	"critical": PriorityCritical,
	"crit":     PriorityCritical,
	"alta":     PriorityHigh,
	"high":     PriorityHigh,
	"alt":      PriorityHigh,
	"media":    PriorityMedium,
	"média":    PriorityMedium,
	"medium":   PriorityMedium,
	"med":      PriorityMedium,
	"normal":   PriorityMedium,
	"baixa":    PriorityLow,
	"low":      PriorityLow,
}

func parsePriority(input string) (rest, priority string) {
	fields := strings.Fields(input)
	out := fields[:0]
	for _, f := range fields {
		if strings.HasPrefix(f, "!") && len(f) > 1 {
			if p, ok := priorityAliases[strings.ToLower(f[1:])]; ok {
				priority = p
				continue
			}
		}
		out = append(out, f)
	}
	if priority == "" {
		return input, inferPriority(input)
	}
	return strings.Join(out, " "), priority
}

// importantWords marcam a tarefa como alta quando não há marcador "!": quem
// escreve "urgente" ou "importante" espera o alerta constante, não o único.
var importantWords = map[string]bool{"urgente": true, "importante": true}

// inferPriority devolve alta se o texto tiver uma palavra de importância;
// a palavra fica no texto, só o "!" explícito é removido.
func inferPriority(input string) string {
	for _, f := range strings.FieldsFunc(strings.ToLower(input), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		if importantWords[f] {
			return PriorityHigh
		}
	}
	return ""
}

// ToggleAt conclui ou reabre a tarefa. Concluir uma que se repete agenda a
// próxima ocorrência; reabrir tira essa próxima, se ainda pendente.
func (s *Store) ToggleAt(i int) {
	if i < 0 || i >= len(s.Tasks) {
		return
	}
	t := &s.Tasks[i]
	t.Done = !t.Done
	now := time.Now()
	if t.Done {
		t.DoneAt = &now
	} else {
		t.DoneAt = nil
	}
	if t.Repeat == "" {
		return
	}
	next := nextOccurrence(*t, now)
	if next == "" {
		return
	}
	if t.Done {
		s.Tasks = append(s.Tasks, Task{Text: t.Text, Due: next, DueTime: t.DueTime, Priority: t.Priority, Repeat: t.Repeat, Created: now})
		return
	}
	for j := len(s.Tasks) - 1; j >= 0; j-- {
		o := s.Tasks[j]
		if j != i && !o.Done && o.Repeat == t.Repeat && o.Text == t.Text && o.Due == next {
			s.DeleteAt(j)
			return
		}
	}
}

func (s *Store) DeleteAt(i int) {
	if i >= 0 && i < len(s.Tasks) {
		s.Tasks = append(s.Tasks[:i], s.Tasks[i+1:]...)
	}
}

// parseDue extrai o vencimento de uma tag "@data [hora]" no fim do texto.
// O "@" é ambíguo (e-mails como "time@nelogica", menções), então uma tag que
// não vira data volta como texto comum, sem erro — preservar o "@..." já
// sinaliza ao usuário que não foi agendada. O único caso inequívoco de
// engano é data válida com hora inválida ("@today 99:99"): aí devolve erro,
// porque a intenção de agendar com horário é clara.
func parseDue(input string) (text, due, dueTime string, err error) {
	text = strings.TrimSpace(input)
	idx := strings.LastIndex(text, "@")
	if idx < 0 {
		return text, "", "", nil
	}

	fields := strings.Fields(text[idx+1:])
	if len(fields) == 0 || len(fields) > 2 {
		return text, "", "", nil
	}

	today := time.Now()
	switch strings.ToLower(fields[0]) {
	case "today":
		due = today.Format("2006-01-02")
	case "tomorrow":
		due = today.AddDate(0, 0, 1).Format("2006-01-02")
	default:
		if t, err := time.Parse("2006-01-02", fields[0]); err == nil {
			due = t.Format("2006-01-02")
		}
	}
	if due == "" {
		return text, "", "", nil
	}

	if len(fields) == 2 {
		t, e := time.Parse("15:04", fields[1])
		if e != nil {
			return text, "", "", fmt.Errorf("hora inválida %q — use HH:MM (ex.: @%s 15:00)", fields[1], fields[0])
		}
		dueTime = t.Format("15:04")
	}

	rest := strings.TrimSpace(text[:idx])
	if rest == "" {
		return text, "", "", nil
	}
	return rest, due, dueTime, nil
}
