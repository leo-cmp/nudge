package store

import (
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Envio struct {
	ID, ProjetoID, ProjetoNome, LembreteID, DestinatarioID, DestinatarioNome, Canal, Endereco, Mensagem, Situacao, Erro string
	Tentativas                                                                                                          int
	ProximaEm, CriadoEm                                                                                                 time.Time
	EnviadoEm                                                                                                           *time.Time
}

const selEnvio = `SELECT e.id, e.projeto_id, p.nome, COALESCE(e.lembrete_id,''), e.destinatario_id, d.nome, d.canal, d.endereco,
 e.mensagem, e.situacao, e.erro, e.tentativas, e.proxima_em, e.criado_em, e.enviado_em
FROM envios e JOIN projetos p ON p.id=e.projeto_id JOIN destinatarios d ON d.id=e.destinatario_id `

func (s *Store) envios(where string, args ...any) ([]Envio, error) {
	rows, err := s.db.Query(selEnvio+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Envio
	for rows.Next() {
		var e Envio
		var prox, criado int64
		var enviado sql.NullInt64
		if err := rows.Scan(&e.ID, &e.ProjetoID, &e.ProjetoNome, &e.LembreteID, &e.DestinatarioID, &e.DestinatarioNome, &e.Canal, &e.Endereco,
			&e.Mensagem, &e.Situacao, &e.Erro, &e.Tentativas, &prox, &criado, &enviado); err != nil {
			return nil, err
		}
		e.ProximaEm, e.CriadoEm, e.EnviadoEm = deUnix(prox), deUnix(criado), deUnixNulo(enviado)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CriarEnvio(e Envio) (string, error) {
	var lembrete any
	if e.LembreteID != "" {
		lembrete = e.LembreteID
	}
	id := uuid.NewString()
	_, err := s.db.Exec(`INSERT INTO envios (id, projeto_id, lembrete_id, destinatario_id, mensagem, proxima_em, criado_em) VALUES (?,?,?,?,?,?,?)`,
		id, e.ProjetoID, lembrete, e.DestinatarioID, e.Mensagem, unix(e.ProximaEm), unix(e.CriadoEm))
	return id, err
}

// EnviosPorIDs devolve só os envios pedidos que ainda estão pendentes.
func (s *Store) EnviosPorIDs(ids []string) ([]Envio, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return s.envios(`WHERE e.situacao='pendente' AND e.id IN (?`+strings.Repeat(",?", len(ids)-1)+`) ORDER BY e.proxima_em`, args...)
}

func (s *Store) EnviosPendentes(agora time.Time) ([]Envio, error) {
	return s.envios(`WHERE e.situacao='pendente' AND e.proxima_em <= ? ORDER BY e.proxima_em LIMIT 100`, unix(agora))
}

func (s *Store) MarcarEnviado(id, projetoID string, agora time.Time) error {
	if _, err := s.db.Exec(`UPDATE envios SET situacao='enviado', tentativas=tentativas+1, erro='', enviado_em=? WHERE id=?`, unix(agora), id); err != nil {
		return err
	}
	_, err := s.db.Exec(`UPDATE projetos SET ultimo_envio_em=? WHERE id=?`, unix(agora), projetoID)
	return err
}

func (s *Store) MarcarFalha(id string, tentativas int, erro string, proxima *time.Time) error {
	if proxima == nil {
		_, err := s.db.Exec(`UPDATE envios SET situacao='falhou', tentativas=?, erro=? WHERE id=?`, tentativas, erro, id)
		return err
	}
	_, err := s.db.Exec(`UPDATE envios SET tentativas=?, erro=?, proxima_em=? WHERE id=?`, tentativas, erro, unix(*proxima), id)
	return err
}

func (s *Store) ListarEnvios(projetoNome, situacao string, limite int) ([]Envio, error) {
	where, args := `WHERE 1=1`, []any{}
	if projetoNome != "" {
		where += ` AND p.nome=?`
		args = append(args, projetoNome)
	}
	if situacao != "" {
		where += ` AND e.situacao=?`
		args = append(args, situacao)
	}
	args = append(args, limite)
	return s.envios(where+` ORDER BY e.criado_em DESC LIMIT ?`, args...)
}
