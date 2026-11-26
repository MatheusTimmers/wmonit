// Package attach separa o wmonit em servidor e terminal: o servidor roda em
// segundo plano com a TUI (estado, buscas, lembretes, pedidos do `wmonit ws`)
// e o `wmonit` aberto num terminal só se conecta a ele por um pipe, mostra a
// tela e repassa as teclas. Fechar o terminal não para o wmonit.
package attach

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

// Tipos de quadro trocados pelo pipe: 1 byte de tipo + 4 de tamanho + dados.
const (
	frameHello    byte = 'h' // terminal → servidor: hello; servidor → terminal: helloReply
	frameInput    byte = 'i' // terminal → servidor: bytes do teclado/mouse
	frameResize   byte = 'r' // terminal → servidor: size
	frameExecDone byte = 'x' // terminal → servidor: execDone
	frameOutput   byte = 'o' // servidor → terminal: bytes da tela
	frameExec     byte = 'e' // servidor → terminal: execReq
	frameBye      byte = 'b' // servidor → terminal: motivo do desligamento
	framePing     byte = 'p' // terminal → servidor; resposta com a versão
	frameStop     byte = 's' // terminal → servidor: encerra o servidor
	frameOpen     byte = 'f' // `wmonit ws open` → servidor: alvo; resposta openReply
)

const maxFrame = 16 << 20

type size struct {
	Width  int `json:"w"`
	Height int `json:"h"`
}

type hello struct {
	size
	Open    string `json:"open,omitempty"`
	Version string `json:"version"`
	// Pids: o processo do terminal e os ancestrais dele, para achar a aba
	// em que o wmonit está aberto.
	Pids []int `json:"pids,omitempty"`
}

// openReply diz se o alvo foi entregue a um terminal conectado e em quais
// processos ele roda.
type openReply struct {
	Attached bool  `json:"attached"`
	Pids     []int `json:"pids,omitempty"`
}

type helloReply struct {
	Version string `json:"version"`
}

// execReq pede ao terminal que rode o programa (o editor) nele mesmo.
type execReq struct {
	Path string   `json:"path"`
	Args []string `json:"args"`
	Dir  string   `json:"dir,omitempty"`
}

type execDone struct {
	Err string `json:"err,omitempty"`
}

// conn serializa a escrita de quadros: tela, editor e desligamento saem de
// goroutines diferentes.
type conn struct {
	rw io.ReadWriteCloser
	mu sync.Mutex
}

func (c *conn) send(typ byte, payload []byte) error {
	var hdr [5]byte
	hdr[0] = typ
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)))
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.rw.Write(hdr[:]); err != nil {
		return err
	}
	_, err := c.rw.Write(payload)
	return err
}

func (c *conn) sendJSON(typ byte, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.send(typ, data)
}

func readFrame(r io.Reader) (byte, []byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[1:])
	if n > maxFrame {
		return 0, nil, fmt.Errorf("quadro de %d bytes", n)
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return hdr[0], payload, nil
}

// pipeName é único por pasta de dados: dois wmonit com dados diferentes (o
// demo, um teste) não disputam o mesmo servidor.
func pipeName(dataDir string) string {
	sum := sha1.Sum([]byte(strings.ToLower(dataDir)))
	return "wmonit-" + hex.EncodeToString(sum[:])[:12]
}

// Version identifica o executável: o terminal compara com a do servidor e
// avisa quando o servidor ainda roda um build antigo.
func Version() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", info.Size(), info.ModTime().Unix())
}

// ErrNotRunning diz que não há servidor ouvindo.
var ErrNotRunning = errors.New("o servidor do wmonit não está rodando")
