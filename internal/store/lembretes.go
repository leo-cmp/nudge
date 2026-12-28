package store

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Lembrete struct {
	ID, ProjetoID, ProjetoNome, Mensagem, Tipo, Cron, Situacao string
	Quando, CriadoEm                                           time.Time
	Para                                                       []string // ids; vazio = padrões do projeto
}

const selLembrete = `SELECT l.id, l.projeto_id, p.nome, l.mensagem, l.tipo, l.cron, l.situacao, l.quando, l.criado_em, l.para
FROM lembretes l JOIN projetos p ON p.id = l.projeto_id `

func (s *Store) lembretes(where string, args ...any) ([]Lembrete, error) {
	rows, err := s.db.Query(selLembrete+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lembrete
	for rows.Next() {
		var l Lembrete
		var quando, criado int64
		var para string
		if err := rows.Scan(&l.ID, &l.ProjetoID, &l.ProjetoNome, &l.Mensagem, &l.Tipo, &l.Cron, &l.Situacao, &quando, &criado, &para); err != nil {
			return nil, err
		}
		l.Quando, l.CriadoEm = deUnix(quando), deUnix(criado)
		json.Unmarshal([]byte(para), &l.Para)
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) CriarLembrete(l Lembrete) (string, error) {
	l.ID = uuid.NewString()
	para, _ := json.Marshal(append([]string{}, l.Para...))
	_, err := s.db.Exec(`INSERT INTO lembretes (id, projeto_id, mensagem, tipo, quando, cron, para, criado_em) VALUES (?,?,?,?,?,?,?,?)`,
		l.ID, l.ProjetoID, l.Mensagem, l.Tipo, unix(l.Quando), l.Cron, string(para), unix(l.CriadoEm))
	return l.ID, err
}

func (s *Store) LembretesVencidos(agora time.Time) ([]Lembrete, error) {
	return s.lembretes(`WHERE l.situacao='ativo' AND l.quando <= ? ORDER BY l.quando`, unix(agora))
}

func (s *Store) ConcluirLembrete(id string) error {
	_, err := s.db.Exec(`UPDATE lembretes SET situacao='concluido' WHERE id=?`, id)
	return err
}

func (s *Store) ReagendarLembrete(id string, quando time.Time) error {
	_, err := s.db.Exec(`UPDATE lembretes SET quando=? WHERE id=?`, unix(quando), id)
	return err
}

func (s *Store) ListarLembretes(projetoNome, situacao string) ([]Lembrete, error) {
	if situacao == "" {
		situacao = "ativo"
	}
	where, args := `WHERE (?='todos' OR l.situacao=?)`, []any{situacao, situacao}
	if projetoNome != "" {
		where += ` AND p.nome=?`
		args = append(args, projetoNome)
	}
	return s.lembretes(where+` ORDER BY l.quando LIMIT 200`, args...)
}

func (s *Store) CancelarLembrete(id string) error {
	res, err := s.db.Exec(`UPDATE lembretes SET situacao='cancelado' WHERE id=? AND situacao='ativo'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}
