"""Auditoria de evidência da mensagem final do assistente.

Roda quando você pede: pelo botão "conferir resposta" do bode, ou à mão com
`python claim_check.py --manual <transcript.jsonl> [--cwd <pasta>]`, que imprime
`{"mensagem": ..., "problemas": [...], "pedido": ...}`. Como Stop hook só audita
com CLAIM_CHECK_AUTO=1 no ambiente (antes rodava em toda resposta).

Cada afirmação factual precisa trazer a origem (arquivo:linha, linha de log,
comando + saída, commit/MR, ticket). Sem origem → tem que estar marcada
"NÃO PROVADO". Faltou → bloqueia o Stop e devolve a lista do que corrigir.

O juiz é um `claude -p` aninhado (Opus, só leitura), com hooks desligados.\nO juiz recebe só a mensagem, sem a conversa: confere cada origem citada abrindo-a.
"""
import json
import os
import subprocess
import sys
import tempfile

NESTED_ENV = "CLAIM_CHECK_NESTED"
MIN_CHARS = 10            # mensagem menor que isso não é auditada ("Sim, é morto." já carrega afirmação)
MAX_BLOCKS_PER_PROMPT = 3  # evita laço infinito de revisão
JUDGE_TIMEOUT = 560
MODEL = "opus"

JUDGE_PROMPT = """Você é um auditor de evidência. Abaixo está a MENSAGEM FINAL que um assistente de código vai entregar ao usuário. Você NÃO recebe a conversa nem o que o assistente rodou: a mensagem tem que se provar sozinha, pelas origens que ela mesma cita, e você confere cada origem abrindo-a.

Como auditar:
- Liste cada AFIRMAÇÃO FACTUAL (código, log, dado, número, horário, versão, causa, histórico, comportamento de sistema).
- Para cada uma, ache a origem citada na mensagem (arquivo:linha, link nvim-open:, linha de log, comando, commit/tag) e ABRA: Read com offset na linha, Grep no arquivo, `git show`/`git log`/`git ls-tree` no repo. Arquivos de log são grandes: use Read com offset/limit ou Grep com o padrão, nunca leia inteiro.
- A origem tem que dizer exatamente aquilo. Linha que não existe, que diz outra coisa ou que só se parece = problema ("origem não sustenta").
- Afirmação sem origem citada = problema ("sem origem"), salvo se marcada "NÃO PROVADO" em maiúsculas (com ou sem 🔴).
- Origem que você não consegue abrir (ticket, chat, MR remoto, servidor) só vale para "o que tal pessoa/ticket disse", citada com o identificador; para fato de código/log/sistema = problema ("origem não conferível").

Regras de prova:
- CAUSA ("porque", "por isso", "o motivo"): precisa de prova da causa, não só do sintoma; outra explicação plausível não descartada = problema.
- O QUE UM SISTEMA EXTERNO ENVIOU/FEZ (exchange, corretora, API, outro serviço) só se prova pelo dado BRUTO recebido dele (payload/resposta no log de quem recebeu). Registro montado pelo nosso código (ER, report, record, evento) prova só o que nós montamos = problema ("origem errada: dado derivado").
- NÚMERO/CONTAGEM: refaça a contagem com Grep (output_mode count) na origem citada; valor diferente ou sem como refazer = problema.
- AUSÊNCIA/ZERO ("nenhum", "não aparece"): só vale com controle positivo — o padrão existe (string no código que gera o log, ou casa ao menos um caso). Confira.
- "Único/nunca/só/todos" em código: procure contraexemplo com Grep no repo.
- GENERALIZAÇÃO de uma amostra (um dia, um caso, uma versão) como regra = problema.
- Versão/tag/commit: confira com git no repo.

Não exigem origem: perguntas, recomendações/opiniões apresentadas como tal, propostas, relato do que o assistente fez ("gravei a nota", "atualizei o arquivo"). HIPÓTESE apresentada como tal ("Provável causa:", "Hipótese:") é aceita se cita o dado que a sugere e diz o que falta; não peça para rebaixá-la. Texto de rascunho que o usuário vai enviar: os fatos dentro dele precisam de prova em algum ponto da mensagem (ex.: lista "de onde vem cada ponto").

Liste em "problemas" só o que viola; afirmação ok não entra. Em "motivo", diga o que a origem mostra de fato quando ela não sustenta.

Responda SOMENTE com um JSON, sem texto antes ou depois:
{"ok": true|false, "problemas": [{"afirmacao": "<trecho curto>", "motivo": "<sem origem | origem não sustenta: ... | origem errada: dado derivado | origem não conferível | causa não provada | generalização | contagem não bate: ... | outro: ...>"}]}

==== MENSAGEM FINAL ====
%s
"""


COHERENCE_PROMPT = """Você revisa a CLAREZA de uma mensagem que um assistente vai entregar. Não confira provas; só leia o texto como alguém sem nenhum contexto.

Tarefa:
1. Ache todo fato que a mensagem menciona MAIS DE UMA VEZ (mesmo dado, campo, valor, evento), inclusive dentro de rascunhos de mensagem para terceiros.
2. Em cada menção, identifique QUEM fez/enviou/recebeu/leu. Menção com verbo sem agente explícito ("chegou", "veio", "não veio", "não tem", "recebemos sem", "foi gerado") conta como agente vago.
3. É problema quando um leitor sem contexto pode achar que duas menções se contradizem — tipicamente uma diz que X não existe/não chegou/não veio e outra diz que alguém manda/tem X — mesmo que, lidas com cuidado, as duas sejam verdadeiras sobre pontos diferentes do fluxo.
4. Também é problema frase que diz o contrário de outra frase da mesma mensagem.

Seja rigoroso: na dúvida, aponte. Para cada problema diga as duas frases e como reescrever nomeando o agente de cada uma.

Responda SOMENTE com JSON:
{"ok": true|false, "problemas": [{"afirmacao": "<frase A> × <frase B>", "motivo": "contradição aparente: <como reescrever>"}]}

==== MENSAGEM ====
%s
"""


def run_judge(prompt, env, cwd, tools):
    cmd = ["claude", "-p", "--model", MODEL, "--output-format", "text",
           "--settings", json.dumps({"disableAllHooks": True})]
    if tools:
        cmd += ["--add-dir", "C:/Fontes", "--add-dir", os.path.expanduser("~/.claude"), "--add-dir", tempfile.gettempdir(),
                "--allowedTools", "Read", "Grep", "Glob",
                "Bash(git log:*)", "Bash(git show:*)", "Bash(git ls-tree:*)", "Bash(git tag:*)", "Bash(git -C:*)"]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            text=True, encoding="utf-8", errors="replace", env=env, cwd=cwd,
                            shell=(os.name == "nt"))
    # Entrega o prompt já: o `claude -p` desiste se o stdin ficar 3 s sem dado
    proc.stdin.write(prompt)
    proc.stdin.close()
    return proc, prompt


def parse_verdict(out):
    out = (out or "").strip()
    return json.loads(out[out.find("{"): out.rfind("}") + 1])


def collect(pair, env, cwd, tools):
    """Lê o veredito; saída sem JSON → roda o mesmo juiz de novo, sozinho, uma vez."""
    proc, prompt = pair
    out, err = proc.communicate(timeout=JUDGE_TIMEOUT)
    try:
        return parse_verdict(out)
    except ValueError:
        log_failure(out, err)
        retry, _ = run_judge(prompt, env, cwd, tools)
        out, err = retry.communicate(timeout=JUDGE_TIMEOUT)
        log_failure(out, err)
        return parse_verdict(out)


def log_failure(out, err):
    path = os.path.join(tempfile.gettempdir(), "claude_claim_check", "falhas.log")
    with open(path, "a", encoding="utf-8") as f:
        f.write("=== OUT ===\n%s\n=== ERR ===\n%s\n" % ((out or "")[-3000:], (err or "")[-3000:]))


def load_transcript(path):
    entries = []
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            try:
                entries.append(json.loads(line))
            except ValueError:
                pass
    return entries


def content_blocks(entry):
    msg = entry.get("message") or {}
    content = msg.get("content")
    if isinstance(content, str):
        return [{"type": "text", "text": content}]
    return content if isinstance(content, list) else []


def is_real_user_prompt(entry):
    if entry.get("type") != "user" or entry.get("isMeta") or entry.get("isCompactSummary"):
        return False
    blocks = content_blocks(entry)
    return bool(blocks) and not any(b.get("type") == "tool_result" for b in blocks)


def final_message(entries):
    """O último prompt real do usuário e a mensagem final (texto após a última ferramenta)."""
    # Último prompt real do usuário e a mensagem final (texto após a última ferramenta)
    last_prompt = max((i for i, e in enumerate(entries) if is_real_user_prompt(e)), default=-1)
    final_parts = []
    for e in reversed(entries[last_prompt + 1:]):
        blocks = content_blocks(e)
        # Feedback de Stop hook entra como "user" isMeta; antes dele está a versão já bloqueada
        if e.get("type") == "user" and final_parts:
            break
        if e.get("type") == "assistant":
            texts = [b.get("text", "") for b in blocks if b.get("type") == "text"]
            if any(b.get("type") == "tool_use" for b in blocks):
                break
            final_parts = texts + final_parts
        elif any(b.get("type") == "tool_result" for b in blocks):
            break
    return last_prompt, "\n".join(p for p in final_parts if p).strip()


def audit(final_msg, cwd):
    """Os problemas que os dois juízes acharam (lista vazia: nada a corrigir)."""
    env = dict(os.environ, **{NESTED_ENV: "1"})
    proofs = run_judge(JUDGE_PROMPT % final_msg, env, cwd, tools=True)
    coherence = run_judge(COHERENCE_PROMPT % final_msg, env, cwd, tools=False)
    verdicts = [collect(proofs, env, cwd, True), collect(coherence, env, cwd, False)]
    return [p for v in verdicts if not v.get("ok") for p in (v.get("problemas") or [])]


def correction(problems):
    """O texto que volta ao assistente para ele reescrever."""
    lines = ["- \"%s\": %s" % (p.get("afirmacao", "?"), p.get("motivo", "?")) for p in problems]
    return (
        "AUDITORIA DE EVIDÊNCIA: a mensagem final tem afirmações sem origem comprovada.\n"
        + "\n".join(lines)
        + "\n\nReescreva a mensagem: para cada item, cite a origem (arquivo:linha, linha de log, comando e saída, commit/MR, ticket) "
        "depois de conferi-la, ou marque a afirmação com 🔴 **NÃO PROVADO** (emoji + negrito + maiúsculas). Não invente origem.\n"
        "Fonte que confirma está ao seu alcance → vá buscá-la antes de reescrever. Causa não confirmada → mantenha-a no topo como "
        "`Provável causa: X — falta Y para confirmar`, com a recomendação; não a dilua numa lista de ressalvas de mesmo peso."
    )


def manual(args):
    """--manual <transcript> [--cwd <pasta>]: audita a última resposta e imprime o resultado em JSON."""
    if not args:
        print(json.dumps({"erro": "falta o caminho da conversa (.jsonl)"}, ensure_ascii=False))
        return 2
    path, cwd = args[0], None
    if "--cwd" in args[1:]:
        i = args.index("--cwd")
        cwd = args[i + 1] if i + 1 < len(args) else None
    if not os.path.exists(path):
        print(json.dumps({"erro": "conversa não encontrada: %s" % path}, ensure_ascii=False))
        return 2
    os.makedirs(os.path.join(tempfile.gettempdir(), "claude_claim_check"), exist_ok=True)
    _, final_msg = final_message(load_transcript(path))
    if len(final_msg) < MIN_CHARS:
        print(json.dumps({"mensagem": final_msg, "problemas": [], "pedido": ""}, ensure_ascii=False))
        return 0
    try:
        problems = audit(final_msg, cwd)
    except Exception as exc:
        print(json.dumps({"erro": "a auditoria não rodou (%s: %s)" % (type(exc).__name__, exc)}, ensure_ascii=False))
        return 1
    print(json.dumps({"mensagem": final_msg, "problemas": problems, "pedido": correction(problems) if problems else ""}, ensure_ascii=False))
    return 0


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--manual":
        return manual(sys.argv[2:])
    if os.environ.get(NESTED_ENV) or not os.environ.get("CLAIM_CHECK_AUTO"):
        return 0
    try:
        data = json.load(sys.stdin)
    except ValueError:
        return 0

    path = data.get("transcript_path")
    if not path or not os.path.exists(path):
        return 0
    entries = load_transcript(path)
    last_prompt, final_msg = final_message(entries)
    if len(final_msg) < MIN_CHARS:
        return 0

    # Limite de bloqueios por prompt
    prompt_key = (entries[last_prompt].get("uuid") if last_prompt >= 0 else "none") or "none"
    state_dir = os.path.join(tempfile.gettempdir(), "claude_claim_check")
    os.makedirs(state_dir, exist_ok=True)
    state_file = os.path.join(state_dir, "%s.json" % data.get("session_id", "x"))
    try:
        state = json.load(open(state_file, encoding="utf-8"))
    except (OSError, ValueError):
        state = {}
    blocks_done = state.get(prompt_key, 0)
    if blocks_done >= MAX_BLOCKS_PER_PROMPT:
        print(json.dumps({"systemMessage": "claim-check: limite de %d revisões atingido; mensagem entregue sem nova auditoria." % MAX_BLOCKS_PER_PROMPT}))
        return 0

    cwd = data.get("cwd") or None
    try:
        problems = audit(final_msg, cwd)
    except Exception as exc:  # juiz falhou → não trava o usuário, mas avisa
        print(json.dumps({"systemMessage": "claim-check: auditoria não rodou (%s): mensagem NÃO AUDITADA." % type(exc).__name__}))
        return 0
    if not problems:
        return 0

    state[prompt_key] = blocks_done + 1
    json.dump(state, open(state_file, "w", encoding="utf-8"))
    print(json.dumps({"decision": "block", "reason": correction(problems)}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
