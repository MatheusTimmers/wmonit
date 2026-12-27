# Motor do terminal: trocar o alacritty_terminal pelo libghostty-vt?

Estudo de 27/12/2026. Recomendação: **não trocar agora**; rever quando houver
um binding Rust estável com build MSVC sem Zig, ou se aparecer um problema
concreto que só o ghostty resolve.

## O que o bode usa hoje

- `alacritty_terminal` 0.26.0 (6/4/2026, 4,2 mi downloads, o mesmo motor do Zed).
- Uso concentrado em ~3.250 linhas: `vt.rs` (grade, seleção, busca, cores,
  modos), `margins.rs` (reescrita de tamanho), `kitty.rs` (imagens kitty, feito
  à parte porque o alacritty não tem), `server/terms.rs` e `server/asks.rs`.
- O `Vt` é compartilhado entre threads (`Arc<Mutex<Vt>>`): o servidor responde
  às consultas e a janela desenha.

## As opções em Rust (crates.io, consultado hoje)

| Crate | Versão / data | Observação |
|---|---|---|
| `libghostty-vt` (+ `-sys`) | 0.2.2, 28/9/2026 | "libghostty-vt is pre-1.0, so these bindings do not guarantee compatibility"; compila o C com Zig. |
| `ghostty-vt` (+ `-sys`) | 0.9.0+ghostty-vt.1.0.1, 14/11/2026 | Fork do anterior, feito para o gpui-cn (outro app GPUI), preso ao release oficial vt-1.0.1. Biblioteca pronta só para macOS/iOS/Windows GNU; **Windows MSVC compila do fonte com Zig 0.17 + Windows SDK**, ou usa o zip GNU com `GHOSTTY_VT_PREBUILT_MSVC=1` e o linker lld. |
| `alacritty_terminal` | 0.26.0, 6/4/2026 | Atual. Sem imagens kitty (o pedido de sixel, alacritty#910, está aberto desde 2017 e o mantenedor não quer), sem agrupamento de grafemas. |

Os dois bindings ghostty dizem: os handles são `!Send + !Sync` ("drive a
terminal from one thread").

## Medição (feita aqui, Linux, 4 núcleos, build release)

Compilei o libghostty-vt 1.0.1 do fonte com Zig 0.17.1. As imagens kitty
ficaram desligadas porque uma dependência (wuffs) não está acessível desta
rede. Comparei com o alacritty_terminal 0.26 numa grade de 120×40:

| Carga (64 MB) | alacritty | ghostty |
|---|---|---|
| Texto puro (um `cat` grande) | 83 MB/s | 725 MB/s (~9×) |
| Tela de TUI redesenhada (cores 24 bits, cursor, saída sincronizada) | 144 MB/s | 217 MB/s (~1,5×) |

Largura (coluna do cursor depois do texto):

| Texto | alacritty | ghostty | Certo |
|---|---|---|---|
| 👨‍👩‍👧 (ZWJ) | 6 | 2 | 2 |
| ❤️ (VS16) | 1 | 2 | 2 |
| 👍🏽 (tom de pele) | 4 | 2 | 2 |
| 🇧🇷, é, 日本 | iguais | iguais | — |

## O que se ganharia

1. Emoji compostos com a largura certa. Hoje, uma linha com 👍🏽 desalinha o
   resto daquela linha no TUI. Raro no dia a dia (Claude Code usa ⏺ ⎿ ✔, que
   já saem certos).
2. Imagens kitty nativas, mas o bode já tem as suas (`kitty.rs`).
3. Parser mais rápido. Hoje não é gargalo: o Claude escreve poucos KB/s. Só
   apareceria num log enorme (64 MB: 0,8 s contra 0,09 s).

## O que custaria

1. **Build no Windows:** o CI (windows-2022, MSVC) precisaria do Zig 0.17 e
   de rede para release.files.ghostty.org, ou de trocar para o lld. É mais uma
   ferramenta para o bode compilar na sua máquina.
2. **Threads:** handles `!Send`, então cada terminal precisaria de uma thread
   dona e de troca de mensagens no lugar do `Arc<Mutex<Vt>>`. Isso mexe no
   servidor e na janela.
3. **Reescrita de ~3.000 linhas**, entre elas seleção, busca, hints, cores,
   modos e respostas às consultas. Todas já testadas no Windows.
4. **Bindings novos:** `ghostty-vt` tem um mantenedor e versão 0.x que muda a
   cada mês; o outro ainda fala da API C pré-1.0.

## Quando rever

- Um binding Rust 1.x com biblioteca pronta para MSVC (sem Zig).
- Ou um problema real: emoji desalinhando o Claude, lentidão com logs grandes,
  algum programa que só o ghostty desenha certo.

## Fontes

- crates.io API: `libghostty-vt`, `libghostty-vt-sys`, `ghostty-vt`,
  `ghostty-vt-sys`, `alacritty_terminal` (versões, datas, READMEs).
- https://github.com/alacritty/alacritty/issues/910 (imagens no alacritty).
- https://github.com/nklmilojevic/ghostty-vt-rs/pull/19 (outro binding, 1.1.0).
- Código-fonte do Ghostty, tag `vt-1.0.1` (github.com/ghostty-org/ghostty).
- Não acessíveis desta rede (só pela busca): mitchellh.com/writing/libghostty-1-0,
  paneflow.dev/blog/libghostty-windows.
