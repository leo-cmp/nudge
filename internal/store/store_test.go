package store

import (
	"path/filepath"
	"testing"
)

func novo(t *testing.T) *Store {
	t.Helper()
	s, err := Abrir(filepath.Join(t.TempDir(), "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAbrirCriaEsquema(t *testing.T) {
	s := novo(t)
	for _, tabela := range []string{"destinatarios", "codigos_entrada", "projetos", "projeto_destinatarios", "lembretes", "envios"} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, tabela).Scan(&n); err != nil || n != 1 {
			t.Fatalf("tabela %s não existe (%v)", tabela, err)
		}
	}
}
