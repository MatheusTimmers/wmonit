package claude

import (
	"fmt"
	"path/filepath"
	"strings"
)

const TaskFile = "WMONIT_TASK.md"

const (
	DigestFile = "pendencias.md"
	ReplyFile  = "resposta.md"
)

type TaskContext struct {
	Key         string
	Title       string
	URL         string
	UserNote    string
	Description string
	Comments    []string
	MRInfo      string
	Template    string
	HasBranch   bool
	// Notes são as anotações de workspaces anteriores da mesma tarefa
	// (o que foi feito, decidido e o que falta).
	Notes string
	// Service, MemoryDir e MemoryIndex são o serviço e a memória do Claude
	// Code do checkout principal dele (ServiceMemory).
	Service     string
	MemoryDir   string
	MemoryIndex string
	// Base é a branch alvo do MR ("develop no projeto grupo/repo") — a base
	// certa do diff, que nem sempre é o default do remoto (hotfix → master).
	Base string
}

func (c TaskContext) header() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tarefa %s: %s\n", c.Key, c.Title)
	if c.URL != "" {
		fmt.Fprintf(&b, "Link: %s\n", c.URL)
	}
	b.WriteString("\n")
	if n := strings.TrimSpace(c.UserNote); n != "" {
		b.WriteString("Explicação de quem pediu (a fonte mais importante — em conflito com o resto, vale esta):\n")
		b.WriteString(n + "\n\n")
	}
	if d := strings.TrimSpace(c.Description); d != "" {
		b.WriteString("Descrição da tarefa:\n" + d + "\n\n")
	}
	if len(c.Comments) > 0 {
		b.WriteString("Comentários da tarefa:\n")
		for _, cm := range c.Comments {
			b.WriteString("- " + cm + "\n")
		}
		b.WriteString("\n")
	}
	if n := strings.TrimSpace(c.Notes); n != "" {
		b.WriteString("Anotações de workspaces anteriores desta tarefa (o que já foi feito e decidido — confira no código antes de confiar):\n")
		b.WriteString(n + "\n\n")
	}
	if c.MemoryDir != "" {
		b.WriteString(c.memory())
	}
	if c.Base != "" {
		b.WriteString("Branch alvo do MR (base do diff): " + c.Base + " — use o remoto que aponta para esse projeto, atualizado com fetch.\n\n")
	}
	if mi := strings.TrimSpace(c.MRInfo); mi != "" {
		b.WriteString("Merge request relacionado:\n" + mi + "\n\n")
	}
	if t := strings.TrimSpace(c.Template); t != "" {
		b.WriteString("Instruções específicas deste serviço:\n" + t + "\n\n")
	}
	b.WriteString(buildNotes())
	return b.String()
}

// memory leva ao workspace a memória do serviço: o worktree tem pasta de
// memória própria e não carrega a do checkout principal.
func (c TaskContext) memory() string {
	var b strings.Builder
	dir := filepath.ToSlash(c.MemoryDir)
	if idx := strings.TrimSpace(c.MemoryIndex); idx != "" {
		fmt.Fprintf(&b, "Memória do serviço %s — regras e invariantes aprendidos em outras tarefas (índice; leia o arquivo antes de mexer no assunto dele). Pasta: %s\n", c.Service, dir)
		b.WriteString(idx + "\n")
	} else {
		fmt.Fprintf(&b, "Memória do serviço %s: ainda vazia. Pasta: %s\n", c.Service, dir)
	}
	b.WriteString("Fato que vale para o serviço além desta tarefa (invariante, fluxo, contrato, config): grave nessa pasta sem perguntar, só depois de conferir no código (hipótese fica como wmonit_note kind=premissa) — ajuste o arquivo do assunto se já existir, senão crie um no formato dos existentes, com verificado: <data> e simbolos: [...] no frontmatter, e acrescente a linha no MEMORY.md — e registre na tarefa uma wmonit_note citando o nome do arquivo. NÃO use a memória automática desta conversa para isso: ela é do worktree e morre com ele.\n\n")
	return b.String()
}

func buildNotes() string {
	var b strings.Builder
	b.WriteString("Build e testes neste worktree:\n")
	b.WriteString("- NÃO rode build nem testes: o worktree isolado não builda (submodules e dependências não resolvem nele).\n")
	b.WriteString("- A validação (build/testes) fica por conta do usuário depois do merge da branch.\n\n")
	return b.String()
}

// skillNotes diz quando usar as skills do usuário neste fluxo — a lista
// delas o Claude Code já carrega; o que falta é a regra de quando.
func skillNotes() string {
	var b strings.Builder
	b.WriteString("Skills a usar quando o caso aparecer, mesmo sem eu pedir:\n")
	b.WriteString("- Antes de cada commit que mexe em código Delphi (.pas/.dpr/.inc): /delphi-header-review sobre o que vai no commit.\n")
	b.WriteString("- Mudou layout gravado/lido, SELECT, enum ou constante compartilhada entre repos: /static-test sobre o último commit.\n")
	b.WriteString("- Para saber quem chama um método ou seguir o fluxo até o próximo log: /delphi-callflow.\n")
	b.WriteString("- Dúvida sobre o que a tarefa pede: /jira-task na issue.\n")
	b.WriteString("- Antes de dar o trabalho por terminado: /review-mine na branch; corrija os achados que forem bug claro e liste os demais no resumo.\n")
	b.WriteString("- NÃO use /runtime-test nem /delphi-build por conta própria: só quando eu pedir.\n")
	b.WriteString("- Ao fechar uma etapa (plano definido, decisão de design, commit feito, bloqueio): registre uma nota curta com a ferramenta wmonit_note, com o kind certo (plano, decisao, premissa, commit, bloqueio, falta) — o que foi feito, decidido e o que falta. Decisão revista: nova nota com replaces=#id da antiga. A cada marco, atualize também o resumo da tarefa: kind=estado (onde está, o que falta, premissas abertas) — o novo substitui o anterior sozinho. As notas voltam no contexto se a tarefa for reaberta; premissa lida ali → conferir no código antes de construir em cima.\n")
	b.WriteString("- Problema que parece já visto (erro, comportamento, decisão parecida): wmonit_search nas anotações das minhas outras tarefas antes de investigar do zero.\n\n")
	return b.String()
}

func AgentPrompt(c TaskContext) string {
	var b strings.Builder
	b.WriteString("Você está num workspace do herdr dedicado a esta tarefa; eu acompanho pelo wmonit e entro na conversa quando precisar.\n\n")
	b.WriteString(c.header())
	// o procedimento (entender, buscar o que existe, planejar, implementar,
	// revisar o próprio diff, fechar) é da skill: muda sem recompilar o wmonit
	b.WriteString("Como trabalhar:\n")
	b.WriteString("- Rode a skill /implement para esta tarefa, nesta branch (você já está nela). A tarefa acima já é o ticket: não precisa buscá-lo de novo.\n")
	if c.HasBranch {
		b.WriteString("- Esta branch já existia e pode conter trabalho em andamento: revise os commits e o diff contra a branch base antes de mexer.\n")
	}
	b.WriteString("- Commit: se a branch ainda não tem commit da tarefa (log da branch base até HEAD), faça um seguindo a convenção do CLAUDE.md; se já tem, NÃO crie outro nem faça amend — deixe as alterações sem commit e avise que o amend é meu. NÃO faça push.\n")
	fmt.Fprintf(&b, "- NÃO commite o %s.\n\n", TaskFile)
	b.WriteString(skillNotes())
	return b.String()
}

func ReviewMRPrompt(c TaskContext) string {
	var b strings.Builder
	b.WriteString("Você está me ajudando a REVISAR um merge request que outra pessoa abriu. NÃO modifique código — apenas analise e me dê um parecer de review.\n\n")
	b.WriteString(c.header())
	b.WriteString("O worktree já está na branch deste MR. Sua missão:\n")
	b.WriteString(RemoteCheck)
	b.WriteString("- Rode a skill /review-theirs sobre a branch deste MR, usando como base a branch alvo indicada acima (sem ela, a default do remoto).\n")
	b.WriteString("- Não repita o que já está nos comentários do MR acima; se um achado seu já foi apontado, diga e siga.\n")
	b.WriteString("- NÃO poste, responda nem resolva nada no GitLab. A revisão é por leitura: build e testes ficam comigo.\n")
	b.WriteString("- Entregue: (1) um resumo do que o MR faz; (2) os pontos encontrados como comentários de review prontos para eu colar no GitLab, cada um com arquivo:linha e a sugestão; (3) uma recomendação final — APROVAR ou PEDIR AJUSTES — justificada.\n")
	return b.String()
}

func ApplyReviewPrompt(c TaskContext) string {
	var b strings.Builder
	b.WriteString("Você está num workspace do herdr dedicado a esta tarefa; eu acompanho pelo wmonit e entro na conversa quando precisar.\n\n")
	b.WriteString(c.header())
	b.WriteString("O MR desta branch é meu e voltou da revisão. Sua missão:\n")
	b.WriteString("- Rode a skill /mr-comments-apply: ela busca os comentários não resolvidos do MR desta branch, aplica os que estão claramente certos e reporta os demais.\n")
	b.WriteString("- Siga as convenções do código existente e as do CLAUDE.md.\n")
	b.WriteString("- NÃO commite: o commit da tarefa já existe no MR e o amend é meu — deixe as alterações sem commit. NÃO faça push e NÃO responda nem resolva threads no GitLab.\n")
	fmt.Fprintf(&b, "- NÃO commite o %s.\n", TaskFile)
	b.WriteString("- Ao final, liste cada comentário: aplicado, não aplicado (com o motivo) ou pendente de decisão minha.\n\n")
	b.WriteString(skillNotes())
	return b.String()
}

func SelfReviewPrompt(c TaskContext) string {
	var b strings.Builder
	b.WriteString("Você está num workspace do herdr dedicado a esta tarefa; eu acompanho pelo wmonit e entro na conversa quando precisar.\n\n")
	b.WriteString(c.header())
	b.WriteString("O trabalho desta branch é meu. Sua missão:\n")
	b.WriteString("- Rode a skill /review-mine sobre a branch inteira (commits desde a branch base).\n")
	b.WriteString("- É só relatório: NÃO altere código, NÃO commite, NÃO faça push.\n")
	b.WriteString("- Entregue os achados numerados com arquivo:linha, do mais grave ao menos grave; eu decido o que aplicar e peço nesta mesma conversa.\n")
	return b.String()
}

// RemoteCheck garante que a revisão é do commit atual do MR: o worktree pode
// ter ficado no commit antigo (amend do autor, atualização que falhou).
const RemoteCheck = "- Antes de revisar, confirme que está no commit atual do MR: `git fetch` do remoto de `@{u}` e compare `git rev-parse HEAD` com `git rev-parse @{u}`. " +
	"Diferente e sem mudanças locais → `git reset --hard @{u}` (o worktree de revisão não tem trabalho meu; o autor costuma refazer o commit com amend). " +
	"Com mudanças locais → pare e me avise. Cite no topo do relatório o hash curto do commit revisado.\n"

// ReReviewPrompt pede, na conversa da revisão anterior, a re-revisão do que o
// autor subiu desde o commit revisado; o procedimento é da skill.
func ReReviewPrompt(prevSHA string) string {
	var b strings.Builder
	b.WriteString("O autor subiu ajustes neste MR. Faça a RE-REVISÃO, ainda sem modificar código:\n")
	b.WriteString(RemoteCheck)
	if prevSHA != "" {
		fmt.Fprintf(&b, "- Rode a skill /review-theirs na re-revisão, com o commit da revisão anterior = %s.\n", short(prevSHA))
	} else {
		b.WriteString("- Rode a skill /review-theirs na re-revisão, com o commit da revisão anterior desta conversa.\n")
	}
	return b.String()
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func TicketPrompt(c TaskContext) string {
	var b strings.Builder
	b.WriteString("Você está num workspace do herdr dedicado a esta tarefa; eu acompanho pelo wmonit e entro na conversa quando precisar.\n\n")
	b.WriteString(c.header())
	b.WriteString("Esta tarefa é um chamado: um relato do suporte sobre um problema num serviço. Sua missão é uma ANÁLISE PRÉVIA — eu guio os próximos passos nas mensagens seguintes.\n")
	b.WriteString("- Rode a skill /ticket-analysis nesta issue, começando pela fase 1 (análise prévia); as fases seguintes (log que eu fornecer, .md da análise) só quando eu pedir.\n")
	b.WriteString("- Use só o que já está no chamado: trechos de log colados no texto, prints e a lista de anexos. NÃO baixe arquivos de log nem busque logs nos servidores.\n")
	b.WriteString("- Se não der para saber com segurança de que serviço e de que parte dele o relato fala, PARE e me pergunte antes de seguir — não chute.\n")
	b.WriteString("- NÃO altere código, NÃO commite, NÃO faça push e NÃO comente nem transicione nada no Jira.\n")
	fmt.Fprintf(&b, "- NÃO commite o %s nem a pasta _logs/ nem o .md da análise.\n", TaskFile)
	return b.String()
}

func FreePrompt(service, note string) string {
	var b strings.Builder
	b.WriteString("Você está num workspace do herdr; eu acompanho pelo wmonit e entro na conversa quando precisar.\n\n")
	fmt.Fprintf(&b, "Serviço: %s\n\n", service)
	b.WriteString("Tarefa:\n" + strings.TrimSpace(note) + "\n\n")
	b.WriteString("Siga as convenções do CLAUDE.md. Se uma dúvida bloquear, pare e pergunte. Ao final, resuma o que foi feito.\n\n")
	b.WriteString(skillNotes())
	return b.String()
}

func ContextOnly(c TaskContext) string {
	var b strings.Builder
	b.WriteString("Contexto da tarefa deste workspace (ainda sem pedido de trabalho — espere minhas instruções).\n\n")
	b.WriteString(c.header())
	return b.String()
}

func Kickoff() string {
	return fmt.Sprintf("Leia o arquivo %s na raiz do projeto: ele traz a tarefa e as instruções. Siga-as.", TaskFile)
}

func DigestHeader(dir, readCmd string) string {
	var b strings.Builder
	b.WriteString("# Pendências\n\n")
	b.WriteString("Abaixo está o estado de tudo o que eu tenho em aberto: os workspaces do herdr (cada um é uma tarefa, com um Claude trabalhando nela) com as anotações de cada tarefa, as issues do Jira, os MRs do GitLab e as minhas tarefas locais.\n\n")
	fmt.Fprintf(&b, "Rode a skill /pendencias sobre este resumo. A proposta vai para %s (sobrescreva o arquivo inteiro): o wmonit mostra esse arquivo.\n\n", filepath.Join(dir, ReplyFile))
	b.WriteString("Para investigar: `" + readCmd + "` mostra a tela de um agent; nos repositórios, `git status`, `git log`, `git diff` e `git show` dentro da pasta. Esses comandos e a leitura de arquivos já estão liberados. NÃO execute nenhuma operação antes de eu escolher os números da proposta.\n\n")
	return b.String()
}

func DigestKickoff(dir string) string {
	return fmt.Sprintf("Atualizei o %s. Rode /pendencias sobre ele, escrevendo a proposta em %s.", filepath.Join(dir, DigestFile), filepath.Join(dir, ReplyFile))
}
