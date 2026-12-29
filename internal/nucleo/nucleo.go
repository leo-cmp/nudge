package nucleo

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/leomaciel/nudge/internal/agenda"
	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/store"
)

type ErroUsuario struct{ Msg string }

func (e *ErroUsuario) Error() string { return e.Msg }

func erro(format string, a ...any) error { return &ErroUsuario{Msg: fmt.Sprintf(format, a...)} }

type Nucleo struct {
	S      *store.Store
	Canais map[string]canal.Canal
	Agora  func() time.Time
	mu     sync.Mutex // agendador e avisos imediatos não processam a fila ao mesmo tempo
}

var nomeProjeto = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)

func (n *Nucleo) Projeto(nome string) (store.Projeto, error) {
	nome = strings.ToLower(strings.TrimSpace(nome))
	if !nomeProjeto.MatchString(nome) {
		return store.Projeto{}, erro("nome de projeto inválido: use letras minúsculas, números, ponto, hífen ou _ (até 40)")
	}
	return n.S.ProjetoPorNome(nome, n.Agora())
}

func Formatar(projeto, mensagem string) string {
	return "<b>" + html.EscapeString(projeto) + "</b>\n" + html.EscapeString(mensagem)
}

func (n *Nucleo) destinos(p store.Projeto, para []string) ([]store.Destinatario, error) {
	if len(para) > 0 {
		achados, faltando, err := n.S.DestinatariosPorNome(para)
		if err != nil {
			return nil, err
		}
		if len(faltando) > 0 {
			todos, _ := n.S.ListarDestinatarios()
			nomes := make([]string, len(todos))
			for i, d := range todos {
				nomes[i] = d.Nome
			}
			return nil, erro("destinatário desconhecido: %s. Os válidos são: %s", strings.Join(faltando, ", "), strings.Join(nomes, ", "))
		}
		return achados, nil
	}
	if len(p.Destinatarios) == 0 {
		return nil, erro("o projeto %s não tem destinatários; escolha no painel ou passe para", p.Nome)
	}
	var out []store.Destinatario
	for _, id := range p.Destinatarios {
		if d, err := n.S.Destinatario(id); err == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

func (n *Nucleo) enfileirar(p store.Projeto, lembreteID, mensagem string, dests []store.Destinatario) ([]string, error) {
	agora := n.Agora()
	var ids []string
	for _, d := range dests {
		if d.Pausado {
			continue
		}
		id, err := n.S.CriarEnvio(store.Envio{ProjetoID: p.ID, LembreteID: lembreteID, DestinatarioID: d.ID, Mensagem: mensagem, ProximaEm: agora, CriadoEm: agora})
		if err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// Avisar enfileira o aviso e tenta enviar só os envios criados aqui; o resto da fila fica para o Tick.
// Devolve quantos envios foram criados e quantos já saíram (os demais ficam para nova tentativa).
func (n *Nucleo) Avisar(p store.Projeto, mensagem string, para []string) (criados, enviados int, err error) {
	if strings.TrimSpace(mensagem) == "" {
		return 0, 0, erro("a mensagem está vazia")
	}
	dests, err := n.destinos(p, para)
	if err != nil {
		return 0, 0, err
	}
	ids, err := n.enfileirar(p, "", mensagem, dests)
	if err != nil {
		return len(ids), 0, err
	}
	meus, err := n.S.EnviosPorIDs(ids)
	if err != nil {
		return len(ids), 0, err
	}
	n.mu.Lock()
	enviados = n.processar(meus)
	n.mu.Unlock()
	return len(ids), enviados, nil
}

func lerQuando(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(store.Fuso), nil
	}
	for _, f := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(f, s, store.Fuso); err == nil {
			return t, nil
		}
	}
	return time.Time{}, erro("quando inválido: use ISO-8601, ex.: 2027-01-31T09:00:00")
}

func (n *Nucleo) Lembrar(p store.Projeto, mensagem, quando, cron string, para []string) (store.Lembrete, error) {
	if strings.TrimSpace(mensagem) == "" {
		return store.Lembrete{}, erro("a mensagem está vazia")
	}
	if (quando == "") == (cron == "") {
		return store.Lembrete{}, erro("informe exatamente um: quando (envio único) ou cron (recorrente)")
	}
	dests, err := n.destinos(p, para)
	if err != nil {
		return store.Lembrete{}, err
	}
	ids := []string{}
	if len(para) > 0 {
		for _, d := range dests {
			ids = append(ids, d.ID)
		}
	}
	agora := n.Agora()
	l := store.Lembrete{ProjetoID: p.ID, ProjetoNome: p.Nome, Mensagem: mensagem, Para: ids, Situacao: "ativo", CriadoEm: agora}
	if cron != "" {
		if err := agenda.Validar(cron); err != nil {
			return l, erro("%s", err.Error())
		}
		l.Tipo, l.Cron = "recorrente", cron
		l.Quando, _ = agenda.Proximo(cron, agora)
	} else {
		t, err := lerQuando(quando)
		if err != nil {
			return l, err
		}
		if t.Before(agora.Add(-time.Minute)) {
			return l, erro("o horário já passou: %s", t.Format("02/01/2006 15:04"))
		}
		l.Tipo, l.Quando = "unico", t
	}
	l.ID, err = n.S.CriarLembrete(l)
	return l, err
}

func (n *Nucleo) Cancelar(id string) error {
	if err := n.S.CancelarLembrete(id); errors.Is(err, store.ErrNaoEncontrado) {
		return erro("lembrete %s não encontrado ou já encerrado", id)
	} else {
		return err
	}
}

func (n *Nucleo) Testar(destinatarioID string) error {
	d, err := n.S.Destinatario(destinatarioID)
	if err != nil {
		return err
	}
	c, ok := n.Canais[d.Canal]
	if !ok {
		return erro("canal %s não configurado", d.Canal)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return c.Enviar(ctx, d.Endereco, Formatar("nudge", "Teste do nudge"))
}

// Tick roda a cada 15 s: dispara lembretes vencidos e reenvia o que está na fila.
func (n *Nucleo) Tick() {
	n.mu.Lock()
	defer n.mu.Unlock()
	agora := n.Agora()
	vencidos, err := n.S.LembretesVencidos(agora)
	if err != nil {
		log.Printf("agendador: %v", err)
	}
	for _, l := range vencidos {
		p, err := n.S.Projeto(l.ProjetoID)
		if err != nil {
			continue
		}
		var dests []store.Destinatario
		if len(l.Para) > 0 {
			for _, id := range l.Para {
				if d, err := n.S.Destinatario(id); err == nil {
					dests = append(dests, d)
				}
			}
		} else {
			dests, _ = n.destinos(p, nil)
		}
		if len(dests) == 0 {
			log.Printf("agendador: lembrete %s sem destinatários", l.ID)
		}
		if _, err := n.enfileirar(p, l.ID, l.Mensagem, dests); err != nil {
			log.Printf("agendador: lembrete %s: %v", l.ID, err)
			continue
		}
		if l.Tipo == "recorrente" {
			prox, err := agenda.Proximo(l.Cron, agora)
			if err != nil {
				n.S.ConcluirLembrete(l.ID)
				continue
			}
			n.S.ReagendarLembrete(l.ID, prox)
		} else {
			n.S.ConcluirLembrete(l.ID)
		}
	}
	n.processarFila()
}

var esperas = []time.Duration{time.Minute, 5 * time.Minute}

// processarFila exige n.mu travado.
func (n *Nucleo) processarFila() {
	agora := n.Agora()
	fila, err := n.S.EnviosPendentes(agora)
	if err != nil {
		log.Printf("fila: %v", err)
		return
	}
	n.processar(fila)
}

// processar tenta enviar cada envio e devolve quantos saíram. Exige n.mu travado.
func (n *Nucleo) processar(fila []store.Envio) (enviados int) {
	agora := n.Agora()
	for _, e := range fila {
		c, ok := n.Canais[e.Canal]
		if !ok {
			n.S.MarcarFalha(e.ID, e.Tentativas+1, "canal "+e.Canal+" não configurado", nil)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := c.Enviar(ctx, e.Endereco, Formatar(e.ProjetoNome, e.Mensagem))
		cancel()
		if err == nil {
			n.S.MarcarEnviado(e.ID, e.ProjetoID, agora)
			enviados++
			continue
		}
		tent := e.Tentativas + 1
		var prox *time.Time
		if tent < 3 {
			t := agora.Add(esperas[tent-1])
			prox = &t
		}
		n.S.MarcarFalha(e.ID, tent, err.Error(), prox)
	}
	return enviados
}
