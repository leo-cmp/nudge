package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

var t0 = time.Date(2027, 1, 10, 12, 0, 0, 0, Fuso)

func TestDestinatarioDoChatReativaENomeRepetidoGanhaSufixo(t *testing.T) {
	s := novo(t)
	a, err := s.SalvarDestinatarioDoChat("telegram", "-100", "grupo", "Alertas", t0)
	if err != nil || a.Nome != "Alertas" {
		t.Fatal(a, err)
	}
	b, _ := s.SalvarDestinatarioDoChat("telegram", "-200", "grupo", "alertas", t0)
	if b.Nome != "alertas 2" {
		t.Fatalf("nome repetido: %q", b.Nome)
	}
	s.PausarDestinatario(a.ID, true)
	denovo, _ := s.SalvarDestinatarioDoChat("telegram", "-100", "grupo", "Outro nome", t0)
	if denovo.ID != a.ID || denovo.Pausado {
		t.Fatalf("deveria reativar o mesmo: %+v", denovo)
	}
}

func TestCodigoVenceEUsaUmaVez(t *testing.T) {
	s := novo(t)
	c, _ := s.NovoCodigo(t0)
	if len(c) != 4 {
		t.Fatal(c)
	}
	if ok, _ := s.UsarCodigo(c, t0.Add(31*time.Minute)); ok {
		t.Fatal("vencido não pode valer")
	}
	c2, _ := s.NovoCodigo(t0)
	if ok, _ := s.UsarCodigo(c2, t0.Add(time.Minute)); !ok {
		t.Fatal("válido deveria valer")
	}
	if ok, _ := s.UsarCodigo(c2, t0.Add(2*time.Minute)); ok {
		t.Fatal("segundo uso não pode valer")
	}
}

func TestChaveDoProjeto(t *testing.T) {
	s := novo(t)
	p, _ := s.ProjetoPorNome("fipe", t0)
	p2, _ := s.ProjetoPorNome("fipe", t0)
	if p.ID != p2.ID {
		t.Fatal("deveria reaproveitar o projeto")
	}
	chave, _ := s.GerarChave(p.ID)
	if !strings.HasPrefix(chave, "nk_") || len(chave) != 67 {
		t.Fatal(chave)
	}
	achado, err := s.ProjetoPorChave(chave)
	if err != nil || achado.ID != p.ID {
		t.Fatal(err)
	}
	if _, err := s.ProjetoPorChave("nk_errada"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatal(err)
	}
}

func TestFilaDeEnvios(t *testing.T) {
	s := novo(t)
	p, _ := s.ProjetoPorNome("fipe", t0)
	d, _ := s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", t0)
	s.CriarEnvio(Envio{ProjetoID: p.ID, DestinatarioID: d.ID, Mensagem: "oi", ProximaEm: t0, CriadoEm: t0})
	fila, _ := s.EnviosPendentes(t0)
	if len(fila) != 1 || fila[0].Endereco != "1" || fila[0].ProjetoNome != "fipe" {
		t.Fatalf("%+v", fila)
	}
	s.MarcarEnviado(fila[0].ID, p.ID, t0)
	if fila, _ = s.EnviosPendentes(t0); len(fila) != 0 {
		t.Fatal("enviado não volta pra fila")
	}
	p, _ = s.Projeto(p.ID)
	if p.UltimoEnvioEm == nil {
		t.Fatal("último envio não gravado")
	}
}
