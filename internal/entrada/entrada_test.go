package entrada

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/store"
	"github.com/leomaciel/nudge/internal/telegram"
)

type resp struct{ msgs []string }

func (r *resp) Enviar(_ context.Context, endereco, texto string) error {
	r.msgs = append(r.msgs, endereco+"|"+texto)
	return nil
}

func TestEntrar(t *testing.T) {
	s, _ := store.Abrir(filepath.Join(t.TempDir(), "n.db"))
	defer s.Close()
	agora := time.Date(2027, 1, 10, 12, 0, 0, 0, store.Fuso)
	r := &resp{}
	grupo := telegram.Chat{ID: -100, Type: "supergroup", Title: "Dizit alertas"}

	// outro robô e texto qualquer: ignorados
	Tratar(context.Background(), r, s, "NudgeBot", telegram.Mensagem{Text: "/entrar@OutroBot ABCD", Chat: grupo}, agora)
	Tratar(context.Background(), r, s, "NudgeBot", telegram.Mensagem{Text: "bom dia", Chat: grupo}, agora)
	if len(r.msgs) != 0 {
		t.Fatal(r.msgs)
	}

	// código errado
	Tratar(context.Background(), r, s, "NudgeBot", telegram.Mensagem{Text: "/entrar@NudgeBot ZZZZ", Chat: grupo}, agora)
	if len(r.msgs) != 1 || r.msgs[0] != "-100|Código vencido. Gere outro no painel." {
		t.Fatal(r.msgs)
	}

	// código certo, em minúsculas e com espaços, @ do robô em outra caixa
	c, _ := s.NovoCodigo(agora)
	Tratar(context.Background(), r, s, "NudgeBot", telegram.Mensagem{Text: "  /entrar@nudgebot   " + lower(c) + " ", Chat: grupo}, agora)
	id, _ := s.DestinatarioDoCodigo(c, time.Now())
	d, err := s.Destinatario(id)
	if err != nil || d.Nome != "Dizit alertas" || d.Tipo != "grupo" || d.Endereco != "-100" {
		t.Fatalf("%+v %v", d, err)
	}
	if r.msgs[1] != "-100|Pronto, este chat vai receber os avisos do nudge." {
		t.Fatal(r.msgs)
	}

	// conversa direta, sem @
	c2, _ := s.NovoCodigo(agora)
	Tratar(context.Background(), r, s, "NudgeBot", telegram.Mensagem{Text: "/entrar " + c2, Chat: telegram.Chat{ID: 7, Type: "private", FirstName: "Leo", LastName: "Maciel"}}, agora)
	id, _ = s.DestinatarioDoCodigo(c2, time.Now())
	if d, _ := s.Destinatario(id); d.Nome != "Leo Maciel" || d.Tipo != "pessoa" {
		t.Fatalf("%+v", d)
	}
}

func lower(s string) string { return strings.ToLower(s) }
