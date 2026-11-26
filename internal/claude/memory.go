package claude

import (
	"os"
	"path/filepath"
	"strings"
)

// maxMemoryIndex limita o índice da memória do serviço no contexto.
const maxMemoryIndex = 16000

// ServiceMemory devolve a pasta de memória do Claude Code do checkout
// principal do serviço e o índice dela (MEMORY.md). O workspace roda num
// worktree, que ganha pasta de memória própria e vazia: sem isto, o que se
// aprendeu do serviço em outras tarefas não chega à tarefa.
func ServiceMemory(sourcesDir, service string) (dir, index string) {
	if sourcesDir == "" || service == "" {
		return "", ""
	}
	repo, err := filepath.Abs(filepath.Join(sourcesDir, service))
	if err != nil {
		return "", ""
	}
	dir = filepath.Join(ConfigDir(), "projects", projectSlug(repo), "memory")
	data, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
	if err != nil {
		return dir, ""
	}
	index = strings.TrimSpace(string(data))
	if len(index) > maxMemoryIndex {
		index = index[:strings.LastIndex(index[:maxMemoryIndex], "\n")] + "\n(índice cortado; o resto está no MEMORY.md)"
	}
	return dir, index
}

// projectSlug é o nome que o Claude Code dá à pasta de projeto: o caminho
// com tudo que não é letra ou número trocado por "-" ("C:\Fontes\hades" →
// "C--Fontes-hades").
func projectSlug(path string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		}
		return '-'
	}, path)
}
