package claude

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ArchiveTranscript copia a conversa (o .jsonl e a pasta irmã com subagentes
// e saídas de ferramentas) para dir e devolve onde ela estava. A cópia
// sobrevive à limpeza do Claude Code (cleanupPeriodDays) e à pasta do
// projeto apagada.
func ArchiveTranscript(sessionID, dir string) (string, error) {
	src := TranscriptPath(sessionID)
	if src == "" {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := copyFile(src, filepath.Join(dir, sessionID+".jsonl")); err != nil {
		return "", err
	}
	if err := copyDir(filepath.Join(filepath.Dir(src), sessionID), filepath.Join(dir, sessionID)); err != nil {
		return "", err
	}
	return src, nil
}

// RestoreTranscript devolve a conversa guardada em dir para path, se ela não
// estiver mais em nenhum projeto do Claude.
func RestoreTranscript(sessionID, dir, path string) error {
	if sessionID == "" || path == "" || TranscriptPath(sessionID) != "" {
		return nil
	}
	saved := filepath.Join(dir, sessionID+".jsonl")
	if _, err := os.Stat(saved); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := copyFile(saved, path); err != nil {
		return err
	}
	return copyDir(filepath.Join(dir, sessionID), filepath.Join(filepath.Dir(path), sessionID))
}

// DropArchivedTranscript apaga a cópia guardada da conversa.
func DropArchivedTranscript(sessionID, dir string) {
	if sessionID == "" {
		return
	}
	os.Remove(filepath.Join(dir, sessionID+".jsonl"))
	os.RemoveAll(filepath.Join(dir, sessionID))
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// copyDir copia src para dst; src ausente não é erro.
func copyDir(src, dst string) error {
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.CopyFS(dst, os.DirFS(src))
}
