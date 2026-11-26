package away

import (
	"testing"
	"time"

	"github.com/timmers/wmonit/internal/jira"
)

func iss(id, key string) jira.Issue { return jira.Issue{ID: id, Key: key} }

func TestSyncDetectaVolta(t *testing.T) {
	s, _ := LoadFrom(t.TempDir())
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.Local)

	// 1º refresh: começa a rastrear só as seguidas fora de ROT.
	fol := []jira.Issue{iss("1", "BD-49597"), iss("2", "ROT-89125")}
	back, changed := s.Sync("ROT", fol, nil, true, now)
	if len(back) != 0 || !changed || len(s.Entries) != 1 || s.Entries[0].Key != "BD-49597" {
		t.Fatalf("baseline: back=%v changed=%v entries=%v", back, changed, s.Entries)
	}

	// Voltou para ROT com outra chave: avisa uma vez só.
	fol = []jira.Issue{iss("1", "ROT-93400"), iss("2", "ROT-89125")}
	back, _ = s.Sync("ROT", fol, []jira.Issue{iss("1", "ROT-93400")}, true, now)
	if len(back) != 1 || back[0].Key != "BD-49597" || back[0].Returned != "ROT-93400" {
		t.Fatalf("volta: back=%v", back)
	}
	if back, _ = s.Sync("ROT", fol, []jira.Issue{iss("1", "ROT-93400")}, true, now); len(back) != 0 {
		t.Fatalf("avisou de novo: %v", back)
	}

	// Some depois de 7 dias.
	s.Sync("ROT", fol, []jira.Issue{iss("1", "ROT-93400")}, true, now.AddDate(0, 0, 8))
	if len(s.Entries) != 0 {
		t.Fatalf("não expirou: %v", s.Entries)
	}
}

func TestSyncDescarta(t *testing.T) {
	s, _ := LoadFrom(t.TempDir())
	now := time.Now()
	s.Sync("ROT", []jira.Issue{iss("1", "PI-3887")}, nil, true, now)

	// Mudou de projeto sem voltar: só atualiza a chave.
	s.Sync("ROT", []jira.Issue{iss("1", "PRO-110176")}, []jira.Issue{iss("1", "PRO-110176")}, true, now)
	if len(s.Entries) != 1 || s.Entries[0].Key != "PRO-110176" {
		t.Fatalf("troca de projeto: %v", s.Entries)
	}

	// Falha na busca de seguidas não descarta nada.
	s.Sync("ROT", nil, nil, false, now)
	if len(s.Entries) != 1 {
		t.Fatalf("descartou com falha: %v", s.Entries)
	}

	// Deixou de seguir (ou concluída fora): descarta.
	s.Sync("ROT", nil, nil, true, now)
	if len(s.Entries) != 0 {
		t.Fatalf("não descartou: %v", s.Entries)
	}
}
