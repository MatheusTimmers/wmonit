package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"github.com/timmers/wmonit/internal/config"
	"github.com/timmers/wmonit/internal/notas"
	"github.com/timmers/wmonit/internal/wsctl"
)

// Servidor MCP (stdio) para o Claude Code agir no wmonit com ferramentas
// tipadas em vez de chamar o `wmonit ws` pelo shell. Cada chamada relê os
// arquivos: o processo vive a conversa toda e o wmonit muda por baixo.

const mcpProtocol = "2025-06-18"

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	run         func(cfg config.Config, args map[string]any) (string, error)
}

func schema(required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

const targetDesc = "Workspace alvo: nome, chave do Jira ou MR (backoffice!2370). Vazio = o workspace desta conversa."

func arg(args map[string]any, k string) string {
	v, _ := args[k].(string)
	return v
}

func withAPI(cfg config.Config, fn func(*wsAPI) (string, error)) (string, error) {
	api, err := newWSAPI(cfg)
	if err != nil {
		return "", err
	}
	return fn(api)
}

var mcpTools = []mcpTool{
	{
		Name:        "wmonit_info",
		Description: "Mostra a tarefa do workspace: issue do Jira e status, MR e status, branch, pasta, commits e arquivos alterados.",
		InputSchema: schema(nil, map[string]any{"target": str(targetDesc)}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				in, err := api.info(arg(a, "target"))
				if err != nil {
					return "", err
				}
				return formatInfo(in), nil
			})
		},
	},
	{
		Name:        "wmonit_list",
		Description: "Lista os workspaces ativos do wmonit com issue, MR e estado do Claude; os que esperam o usuário vêm primeiro, com o motivo.",
		InputSchema: schema(nil, map[string]any{}),
		run: func(cfg config.Config, _ map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				list, err := api.list()
				return formatList(list), err
			})
		},
	},
	{
		Name:        "wmonit_today",
		Description: "Retrato do dia gravado pelo wmonit: reviews aguardando o usuário, MRs abertos dele com status, issues em andamento e atribuídas, tarefas manuais pendentes.",
		InputSchema: schema(nil, map[string]any{}),
		run: func(config.Config, map[string]any) (string, error) {
			return todayText(false)
		},
	},
	{
		Name:        "wmonit_note",
		Description: "Anota na tarefa (sempre consolidada pela task do Jira) o que foi feito, decidido ou o que falta. As notas sobrevivem ao fim do workspace, voltam no contexto quando a tarefa for reaberta e são pesquisáveis (wmonit_search). Use frases curtas e factuais, com os nomes exatos (classe, método, commit, MR) para a busca achar.",
		InputSchema: schema([]string{"text"}, map[string]any{
			"text":     str("A anotação, curta e factual."),
			"kind":     map[string]any{"type": "string", "enum": notas.Kinds, "description": "estado (resumo vivo da tarefa: onde está, o que falta, premissas abertas — um só por tarefa, o novo substitui o anterior sozinho e vem primeiro na leitura), plano (abordagem definida), decisao (escolha de design ou do usuário), premissa (suposição em que o trabalho se apoia; \"não verificada\" no texto quando for o caso — verificada/derrubada → nova nota com replaces), commit (commit/amend/push feito), bloqueio, falta (o que ficou pendente), revisao (achado de review), nota (o resto). Estado, plano, decisão e premissa ficam no contexto mesmo quando as notas passam do limite."},
			"replaces": map[string]any{"type": "integer", "description": "Número (#id) da nota que esta torna obsoleta — decisão revista, plano trocado. A antiga sai do contexto."},
			"target":   str("Tarefa: workspace, chave do Jira (ROT-123) ou MR (backoffice!2370) — não precisa de workspace aberto. Vazio = o workspace desta conversa."),
		}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			replaces, _ := a["replaces"].(float64)
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.note(arg(a, "target"), arg(a, "text"), arg(a, "kind"), int64(replaces))
			})
		},
	},
	{
		Name:        "wmonit_notes",
		Description: "Lê as anotações de uma tarefa — com ou sem workspace aberto. Vêm as vigentes (as substituídas saem), uma por linha com #id, data, tipo e MR; passando do limite, plano e decisões ficam e as mais velhas das demais saem.",
		InputSchema: schema(nil, map[string]any{
			"target": str("Tarefa: workspace, chave do Jira (ROT-123) ou MR (backoffice!2370). Vazio = o workspace desta conversa."),
			"all":    map[string]any{"type": "boolean", "description": "Traz todas as vigentes, sem o limite de tamanho."},
		}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			all, _ := a["all"].(bool)
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.notes(arg(a, "target"), all)
			})
		},
	},
	{
		Name:        "wmonit_search",
		Description: "Pesquisa as anotações de todas as tarefas do usuário: decisões, problemas e soluções já vistos. Acha pedaço de palavra (retryqueue acha TRetryQueues) e ignora acento; todos os termos precisam aparecer, cada um com 3+ caracteres. Devolve as mais relevantes com #id, task, data, tipo, serviço e o trecho.",
		InputSchema: schema(nil, map[string]any{
			"query":   str("Termos a procurar (todos precisam aparecer). Vazio = só os filtros, das mais novas para as mais velhas."),
			"task":    str("Só desta tarefa (ROT-123) ou MR."),
			"service": str("Só deste serviço/repositório (hades, backoffice…)."),
			"kind":    map[string]any{"type": "string", "enum": notas.Kinds, "description": "Só deste tipo."},
			"limit":   map[string]any{"type": "integer", "description": "Máximo de resultados (padrão 10, até 50)."},
		}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			limit, _ := a["limit"].(float64)
			q := notas.Query{Text: arg(a, "query"), Task: arg(a, "task"), Service: arg(a, "service"), Kind: arg(a, "kind"), Limit: int(limit)}
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.search(q)
			})
		},
	},
	{
		Name:        "wmonit_tasks",
		Description: "Lista as tarefas manuais pendentes do wmonit (lembretes do usuário).",
		InputSchema: schema(nil, map[string]any{}),
		run: func(config.Config, map[string]any) (string, error) {
			return tasksText()
		},
	},
	{
		Name:        "wmonit_task_add",
		Description: "Adiciona uma tarefa manual no wmonit. Sufixos: @today/@tomorrow/@2026-06-15 com hora opcional (@today 15:00 vira lembrete), !alta/!critica/!media/!baixa para prioridade. Usuário disse que é importante/urgente/não pode esquecer → incluir !alta (ou !critica): só alta/crítica com hora repete o alerta até a tarefa ser concluída; sem isso o lembrete toca uma vez.",
		InputSchema: schema([]string{"text"}, map[string]any{"text": str("Texto da tarefa com os sufixos opcionais.")}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return taskOrder(cfg, "add", arg(a, "text"))
		},
	},
	{
		Name:        "wmonit_task_done",
		Description: "Marca como feita a tarefa manual pendente que contém o trecho dado (recusa se bater com mais de uma).",
		InputSchema: schema([]string{"text"}, map[string]any{"text": str("Trecho do texto da tarefa.")}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return taskOrder(cfg, "done", arg(a, "text"))
		},
	},
	{
		Name:        "wmonit_open",
		Description: "Leva o usuário a uma tarefa: foca o workspace do herdr que já cuida dela, reabre a adormecida ou restaura a arquivada (worktree e conversa, como o a do wmonit), ou abre no popup do wmonit a criação do workspace (o usuário confirma lá).",
		InputSchema: schema([]string{"target"}, map[string]any{"target": str("Chave do Jira (ROT-123), link da issue ou link do MR.")}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.open(arg(a, "target"))
			})
		},
	},
	{
		Name:        "wmonit_create",
		Description: "Cria o workspace de uma issue ou MR no wmonit aberto, como o formulário de criação: worktree, branch, workspace do herdr e o Claude com a tarefa. Chamado do suporte entra no modo de análise sozinho.",
		InputSchema: schema([]string{"target"}, map[string]any{
			"target": str("Chave do Jira (ROT-123), link da issue ou link/referência do MR."),
			"repo":   str("Repositório em C:/Fontes (hades, backoffice…). Obrigatório para issue sem MR."),
			"mode":   str("implement, review (MR de outra pessoa), ticket (chamado), apply-review ou self-review. Vazio = o padrão da tarefa."),
			"note":   str("Explicação do usuário para o Claude do workspace."),
			"send":   map[string]any{"type": "boolean", "description": "Manda a tarefa ao Claude já na criação (padrão true)."},
		}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			send, ok := a["send"].(bool)
			o := wsctl.Order{Target: arg(a, "target"), Repo: arg(a, "repo"), Mode: arg(a, "mode"), Text: arg(a, "note"), NoSend: ok && !send}
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.create(o)
			})
		},
	},
	{
		Name:        "wmonit_send",
		Description: "Entrega um pedido ao Claude de outro workspace. Prefira action: o pedido pronto do menu do Claude no wmonit (mr-comments-apply, review-theirs, review-mine, static-test, runtime-test, jira-task, delphi-header-review, ticket-analysis), que o wmonit monta com os dados da sessão (commit da revisão anterior, issue) e as travas (sem commit/push); recusa a que não cabe no workspace e lista as que cabem. Sem ação pronta (ex.: \"rebase da ROT-123\") → text. Com os dois, o text vai como complemento. Vai para a fila da sessão e sai quando o Claude dele ficar livre; workspace adormecido é reaberto com o pedido. Recusa se já houver pedido esperando ou se o workspace estiver arquivado (restaure com wmonit_open).",
		InputSchema: schema([]string{"target"}, map[string]any{
			"target": str("Workspace de destino: nome, chave do Jira ou MR (backoffice!2370)."),
			"action": str("Ação pronta (nome da skill sem a /); as que cabem em cada workspace estão no resumo de pendências."),
			"text":   str("Pedido em texto livre, como o usuário digitaria — só quando não há ação pronta, ou complemento dela."),
		}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.sendPrompt(arg(a, "target"), arg(a, "action"), arg(a, "text"))
			})
		},
	},
	{
		Name:        "wmonit_ship",
		Description: "Envia a branch do workspace (push) e cria ou atualiza o MR no padrão do usuário, movendo a issue para revisão quando configurado. Ação externa: só quando o usuário pedir.",
		InputSchema: schema(nil, map[string]any{"target": str(targetDesc)}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.order(arg(a, "target"), wsctl.ActShip, false)
			})
		},
	},
	{
		Name:        "wmonit_sleep",
		Description: "Adormece o workspace: fecha no herdr e mantém sessão, worktree e conversa (o usuário retoma pelo wmonit). Adormecer o workspace desta conversa encerra a conversa.",
		InputSchema: schema(nil, map[string]any{"target": str(targetDesc)}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.order(arg(a, "target"), wsctl.ActSleep, false)
			})
		},
	},
	{
		Name:        "wmonit_archive",
		Description: "Arquiva o workspace: fecha no herdr, guarda a conversa do Claude e apaga o worktree (a branch fica); a sessão fica no wmonit como arquivada e o usuário a restaura com a conversa. Recusa com mudanças não commitadas. Arquivar o workspace desta conversa encerra a conversa.",
		InputSchema: schema(nil, map[string]any{"target": str(targetDesc)}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.order(arg(a, "target"), wsctl.ActArchive, false)
			})
		},
	},
	{
		Name:        "wmonit_remove",
		Description: "Remove o workspace: fecha no herdr, apaga o worktree e tira a sessão do wmonit (a branch fica). Recusa com mudanças não commitadas, a menos que discard=true. Antes, confira trabalho não enviado.",
		InputSchema: schema(nil, map[string]any{"target": str(targetDesc), "discard": map[string]any{"type": "boolean", "description": "Descarta mudanças não commitadas. Só com autorização explícita do usuário."}}),
		run: func(cfg config.Config, a map[string]any) (string, error) {
			discard, _ := a["discard"].(bool)
			return withAPI(cfg, func(api *wsAPI) (string, error) {
				return api.order(arg(a, "target"), wsctl.ActRemove, discard)
			})
		},
	},
}

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func mcpCommand(cfg config.Config) {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	out := json.NewEncoder(os.Stdout)
	reply := func(id json.RawMessage, result any, e *rpcErr) {
		msg := map[string]any{"jsonrpc": "2.0", "id": id}
		if e != nil {
			msg["error"] = e
		} else {
			msg["result"] = result
		}
		_ = out.Encode(msg)
	}
	for in.Scan() {
		var m rpcMsg
		if json.Unmarshal(in.Bytes(), &m) != nil {
			reply(json.RawMessage("null"), nil, &rpcErr{-32700, "JSON inválido"})
			continue
		}
		if len(m.ID) == 0 {
			continue // notificação (initialized, cancelled…): sem resposta
		}
		switch m.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(m.Params, &p)
			version := p.ProtocolVersion
			if version == "" {
				version = mcpProtocol
			}
			reply(m.ID, map[string]any{
				"protocolVersion": version,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "wmonit", "version": "0.1.0"},
				"instructions":    "Ferramentas do wmonit, o hub de tarefas (Jira/GitLab) do usuário que abre um workspace do herdr com o Claude para cada tarefa. Sem target, as ferramentas de workspace agem sobre o workspace desta conversa.",
			}, nil)
		case "ping":
			reply(m.ID, map[string]any{}, nil)
		case "tools/list":
			reply(m.ID, map[string]any{"tools": mcpTools}, nil)
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if err := json.Unmarshal(m.Params, &p); err != nil {
				reply(m.ID, nil, &rpcErr{-32602, err.Error()})
				continue
			}
			reply(m.ID, callTool(cfg, p.Name, p.Arguments), nil)
		default:
			reply(m.ID, nil, &rpcErr{-32601, "método desconhecido: " + m.Method})
		}
	}
}

func callTool(cfg config.Config, name string, args map[string]any) map[string]any {
	result := func(text string, isErr bool) map[string]any {
		return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}
	}
	for _, t := range mcpTools {
		if t.Name != name {
			continue
		}
		if args == nil {
			args = map[string]any{}
		}
		text, err := func() (text string, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("falha interna: %v", r)
				}
			}()
			return t.run(cfg, args)
		}()
		if err != nil {
			return result(err.Error(), true)
		}
		return result(text, false)
	}
	return result("ferramenta desconhecida: "+name, true)
}
