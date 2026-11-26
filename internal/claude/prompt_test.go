package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentPrompts(t *testing.T) {
	c := TaskContext{
		Key:         "ABC-123",
		Title:       "corrigir rota",
		URL:         "http://jira/ABC-123",
		UserNote:    "foque no módulo de rotas",
		Description: "descrição aqui",
		Comments:    []string{"Fulano: cuidado com o cache"},
		MRInfo:      "MR hades!9470: já tem um esqueleto",
		Template:    "rode make test",
		HasBranch:   true,
	}
	common := []string{"ABC-123", "corrigir rota", "http://jira/ABC-123", "foque no módulo de rotas",
		"descrição aqui", "cuidado com o cache", "hades!9470", "rode make test", "NÃO rode build nem testes"}
	for name, p := range map[string]string{"agent": AgentPrompt(c), "review": ReviewMRPrompt(c), "context": ContextOnly(c)} {
		for _, want := range common {
			if !strings.Contains(p, want) {
				t.Errorf("%s sem %q:\n%s", name, want, p)
			}
		}
	}
	if p := AgentPrompt(c); !strings.Contains(p, "/implement") || !strings.Contains(p, "trabalho em andamento") || !strings.Contains(p, "NÃO faça push") || !strings.Contains(p, TaskFile) {
		t.Errorf("agent sem guardas:\n%s", p)
	}
	if p := AgentPrompt(TaskContext{Key: "X-1", Title: "t"}); strings.Contains(p, "Descrição da tarefa") || strings.Contains(p, "trabalho em andamento") {
		t.Errorf("agent com seções vazias:\n%s", p)
	}
	if p := ReviewMRPrompt(c); !strings.Contains(p, "NÃO modifique código") {
		t.Errorf("review deveria ser só leitura:\n%s", p)
	}
}

func TestKickoffs(t *testing.T) {
	if !strings.Contains(Kickoff(), TaskFile) {
		t.Error("Kickoff deveria apontar o arquivo da tarefa")
	}
	if k := DigestKickoff("/d"); !strings.Contains(k, DigestFile) || !strings.Contains(k, ReplyFile) || !strings.Contains(k, "/pendencias") {
		t.Errorf("DigestKickoff = %q", k)
	}
	if h := DigestHeader("/d", "herdr agent read x"); !strings.Contains(h, ReplyFile) || !strings.Contains(h, "/pendencias") || !strings.Contains(h, "NÃO execute nenhuma operação") {
		t.Errorf("DigestHeader sem instruções:\n%s", h)
	}
	if p := FreePrompt("wmonit", "  ajustar o rodapé "); !strings.Contains(p, "wmonit") || !strings.Contains(p, "ajustar o rodapé") {
		t.Errorf("FreePrompt = %q", p)
	}
}

func TestOwnWorkPromptsCallSkills(t *testing.T) {
	c := TaskContext{Key: "ROT-1", Title: "t"}
	if p := ApplyReviewPrompt(c); !strings.Contains(p, "/mr-comments-apply") || !strings.Contains(p, "NÃO faça push") {
		t.Fatalf("ApplyReviewPrompt sem a skill ou sem a guarda de push:\n%s", p)
	}
	if p := SelfReviewPrompt(c); !strings.Contains(p, "/review-mine") || !strings.Contains(p, "NÃO altere código") {
		t.Fatalf("SelfReviewPrompt sem a skill ou sem a guarda de só relatório:\n%s", p)
	}
	if p := TicketPrompt(c); !strings.Contains(p, "/ticket-analysis") || !strings.Contains(p, "NÃO baixe") || !strings.Contains(p, "me pergunte") {
		t.Fatalf("TicketPrompt sem a skill, sem a guarda de logs ou sem a pergunta do serviço:\n%s", p)
	}
}

func TestWorkPromptsSaySkillRules(t *testing.T) {
	c := TaskContext{Key: "X-1", Title: "t"}
	for name, p := range map[string]string{"agent": AgentPrompt(c), "apply": ApplyReviewPrompt(c), "free": FreePrompt("svc", "x")} {
		for _, want := range []string{"/delphi-header-review", "/review-mine", "/static-test", "NÃO use /runtime-test nem /delphi-build por conta própria"} {
			if !strings.Contains(p, want) {
				t.Errorf("%s sem %q", name, want)
			}
		}
	}
	if p := ReviewMRPrompt(c); strings.Contains(p, "/delphi-header-review") {
		t.Error("revisão de MR alheio não mexe em código: sem as regras de commit")
	}
}

func TestServiceMemory(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	sources := t.TempDir()
	repo, _ := filepath.Abs(filepath.Join(sources, "backoffice"))
	mem := filepath.Join(cfgDir, "projects", projectSlug(repo), "memory")
	if err := os.MkdirAll(mem, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mem, "MEMORY.md"), []byte("- [Regra X](x.md) — gancho\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, idx := ServiceMemory(sources, "backoffice")
	if dir != mem || !strings.Contains(idx, "Regra X") {
		t.Fatalf("ServiceMemory = %q, %q", dir, idx)
	}
	h := TaskContext{Key: "ROT-1", Service: "backoffice", MemoryDir: dir, MemoryIndex: idx}.header()
	for _, want := range []string{"Memória do serviço backoffice", "Regra X", filepath.ToSlash(mem), "wmonit_note", "morre com ele"} {
		if !strings.Contains(h, want) {
			t.Errorf("header sem %q", want)
		}
	}
	if dir, idx := ServiceMemory(sources, "hades"); dir == "" || idx != "" {
		t.Errorf("serviço sem memória: %q, %q", dir, idx)
	}
	if s := projectSlug(`C:\Fontes\fixgateway_dotnet`); s != "C--Fontes-fixgateway-dotnet" {
		t.Errorf("slug = %q", s)
	}
}
