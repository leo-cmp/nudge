package nucleo

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/store"
)

type canalFalso struct {
	enviados []string
	falhas   int // quantas chamadas seguidas falham
}

func (c *canalFalso) Enviar(_ context.Context, endereco, texto string) error {
	if c.falhas > 0 {
		c.falhas--
		return errors.New("telegram sendMessage: 500 erro")
	}
	c.enviados = append(c.enviados, endereco+"|"+texto)
	return nil
}

type cenario struct {
	n     *Nucleo
	cf    *canalFalso
	agora time.Time
	p     store.Projeto
	leo   store.Destinatario
}

func montar(t *testing.T) *cenario {
	s, err := store.Abrir(filepath.Join(t.TempDir(), "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := &cenario{cf: &canalFalso{}, agora: time.Date(2027, 1, 10, 12, 0, 0, 0, store.Fuso)}
	c.n = &Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": c.cf}, Agora: func() time.Time { return c.agora }}
	c.p, _ = c.n.Projeto("fipe")
	c.leo, _ = s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", c.agora)
	s.DefinirDestinatariosPadrao(c.p.ID, []string{c.leo.ID})
	c.p, _ = s.Projeto(c.p.ID)
	return c
}

func TestAvisarEscapaHTML(t *testing.T) {
	c := montar(t)
	if n, e, err := c.n.Avisar(c.p, "a < b & \"c\"\nfim", nil); err != nil || n != 1 || e != 1 {
		t.Fatal(n, e, err)
	}
	if len(c.cf.enviados) != 1 || c.cf.enviados[0] != "1|<b>fipe</b>\na &lt; b &amp; &#34;c&#34;\nfim" {
		t.Fatalf("%q", c.cf.enviados)
	}
}

func TestAvisarSemDestinatarioOuNomeErrado(t *testing.T) {
	c := montar(t)
	vazio, _ := c.n.Projeto("outro")
	var eu *ErroUsuario
	if _, _, err := c.n.Avisar(vazio, "x", nil); !errors.As(err, &eu) || !strings.Contains(eu.Msg, "não tem destinatários") {
		t.Fatal(err)
	}
	if _, _, err := c.n.Avisar(c.p, "x", []string{"Fulano"}); !errors.As(err, &eu) || !strings.Contains(eu.Msg, "Leo") {
		t.Fatal("deveria listar os nomes válidos:", err)
	}
}

func TestPausadoEhPulado(t *testing.T) {
	c := montar(t)
	c.n.S.PausarDestinatario(c.leo.ID, true)
	if n, _, _ := c.n.Avisar(c.p, "x", nil); n != 0 || len(c.cf.enviados) != 0 {
		t.Fatal("pausado não recebe")
	}
}

func TestTresTentativas(t *testing.T) {
	c := montar(t)
	c.cf.falhas = 3
	c.n.Avisar(c.p, "x", nil) // 1ª falha
	c.agora = c.agora.Add(time.Minute)
	c.n.Tick() // 2ª falha
	c.agora = c.agora.Add(5 * time.Minute)
	c.n.Tick() // 3ª falha
	envios, _ := c.n.S.ListarEnvios("", "", 10)
	if envios[0].Situacao != "falhou" || envios[0].Tentativas != 3 {
		t.Fatalf("%+v", envios[0])
	}
}

func TestLembreteUnicoEFuso(t *testing.T) {
	c := montar(t)
	var eu *ErroUsuario
	if _, err := c.n.Lembrar(c.p, "x", "2027-01-09T09:00:00", "", nil); !errors.As(err, &eu) {
		t.Fatal("horário no passado deveria ser recusado")
	}
	l, err := c.n.Lembrar(c.p, "x", "2027-01-10T13:00:00", "", nil) // sem fuso = São Paulo
	if err != nil || !l.Quando.Equal(time.Date(2027, 1, 10, 13, 0, 0, 0, store.Fuso)) {
		t.Fatal(l.Quando, err)
	}
	c.agora = c.agora.Add(time.Hour)
	c.n.Tick()
	if len(c.cf.enviados) != 1 {
		t.Fatal("não enviou")
	}
	if ativos, _ := c.n.S.ListarLembretes("", "ativo"); len(ativos) != 0 {
		t.Fatal("único deveria concluir")
	}
}

func TestRecorrenteAvancaMesmoComFalha(t *testing.T) {
	c := montar(t)
	l, err := c.n.Lembrar(c.p, "rodar coleta", "", "0 9 L * *", nil)
	if err != nil || !l.Quando.Equal(time.Date(2027, 1, 31, 9, 0, 0, 0, store.Fuso)) {
		t.Fatal(l.Quando, err)
	}
	c.cf.falhas = 1
	c.agora = time.Date(2027, 1, 31, 9, 0, 10, 0, store.Fuso)
	c.n.Tick()
	ativos, _ := c.n.S.ListarLembretes("", "ativo")
	if len(ativos) != 1 || !ativos[0].Quando.Equal(time.Date(2027, 2, 28, 9, 0, 0, 0, store.Fuso)) {
		t.Fatalf("%+v", ativos)
	}
}

func TestLembrarExigeUmDosDois(t *testing.T) {
	c := montar(t)
	var eu *ErroUsuario
	for _, par := range [][2]string{{"", ""}, {"2027-02-01T09:00:00", "@daily"}, {"", "0 9 L * 1"}} {
		if _, err := c.n.Lembrar(c.p, "x", par[0], par[1], nil); !errors.As(err, &eu) {
			t.Errorf("%v deveria ser recusado", par)
		}
	}
}

func TestAvisarSoProcessaOsPropriosEnvios(t *testing.T) {
	c := montar(t)
	outro, _ := c.n.Projeto("outro")
	if _, err := c.n.S.CriarEnvio(store.Envio{ProjetoID: outro.ID, DestinatarioID: c.leo.ID, Mensagem: "antigo", ProximaEm: c.agora, CriadoEm: c.agora}); err != nil {
		t.Fatal(err)
	}
	criados, enviados, err := c.n.Avisar(c.p, "novo", nil)
	if err != nil || criados != 1 || enviados != 1 || len(c.cf.enviados) != 1 || !strings.Contains(c.cf.enviados[0], "novo") {
		t.Fatal(criados, enviados, err, c.cf.enviados)
	}
	c.n.Tick()
	if len(c.cf.enviados) != 2 {
		t.Fatal("o envio antigo deveria sair no Tick:", c.cf.enviados)
	}
}

func TestAvisarContaFalhas(t *testing.T) {
	c := montar(t)
	c.cf.falhas = 1
	criados, enviados, err := c.n.Avisar(c.p, "x", nil)
	if err != nil || criados != 1 || enviados != 0 {
		t.Fatal(criados, enviados, err)
	}
}
