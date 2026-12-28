package entrada

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/leomaciel/nudge/internal/store"
	"github.com/leomaciel/nudge/internal/telegram"
)

type Respondedor interface {
	Enviar(ctx context.Context, endereco, texto string) error
}

func Tratar(ctx context.Context, r Respondedor, s *store.Store, usuarioRobo string, m telegram.Mensagem, agora time.Time) error {
	campos := strings.Fields(m.Text)
	if len(campos) != 2 {
		return nil
	}
	cmd, robo, _ := strings.Cut(campos[0], "@")
	if cmd != "/entrar" || (robo != "" && !strings.EqualFold(robo, usuarioRobo)) {
		return nil
	}
	chat := strconv.FormatInt(m.Chat.ID, 10)
	ok, err := s.UsarCodigo(campos[1], agora)
	if err != nil {
		return err
	}
	if !ok {
		return r.Enviar(ctx, chat, "Código vencido. Gere outro no painel.")
	}
	tipo, nome := "grupo", m.Chat.Title
	if m.Chat.Type == "private" {
		tipo, nome = "pessoa", strings.TrimSpace(m.Chat.FirstName+" "+m.Chat.LastName)
	}
	d, err := s.SalvarDestinatarioDoChat("telegram", chat, tipo, nome, agora)
	if err != nil {
		return err
	}
	if err := s.VincularCodigo(campos[1], d.ID); err != nil {
		return err
	}
	return r.Enviar(ctx, chat, "Pronto, este chat vai receber os avisos do nudge.")
}

// Rodar lê o robô sem parar (espera longa de 30 s) até o ctx acabar.
func Rodar(ctx context.Context, tg *telegram.Cliente, s *store.Store, agora func() time.Time) {
	usuario := ""
	var offset int64
	for ctx.Err() == nil {
		if usuario == "" {
			u, _, err := tg.Eu(ctx)
			if err != nil {
				log.Printf("entrada: %v", err)
				esperar(ctx, 10*time.Second)
				continue
			}
			usuario = u
		}
		ups, err := tg.Atualizacoes(ctx, offset, 30)
		if err != nil {
			log.Printf("entrada: %v", err)
			esperar(ctx, 5*time.Second)
			continue
		}
		for _, u := range ups {
			offset = u.UpdateID + 1
			if u.Message == nil {
				continue
			}
			if err := Tratar(ctx, tg, s, usuario, *u.Message, agora()); err != nil {
				log.Printf("entrada: %v", err)
			}
		}
	}
}

func esperar(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
