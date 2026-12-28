package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
)

type Projeto struct {
	ID, Nome      string
	TemChave      bool
	CriadoEm      time.Time
	UltimoEnvioEm *time.Time
	Destinatarios []string // ids dos padrões
}

func hashChave(chave string) string {
	h := sha256.Sum256([]byte(chave))
	return hex.EncodeToString(h[:])
}

func (s *Store) lerProjeto(where string, arg any) (Projeto, error) {
	var p Projeto
	var chave sql.NullString
	var criado int64
	var ultimo sql.NullInt64
	err := s.db.QueryRow(`SELECT id, nome, chave_hash, criado_em, ultimo_envio_em FROM projetos WHERE `+where, arg).
		Scan(&p.ID, &p.Nome, &chave, &criado, &ultimo)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNaoEncontrado
	}
	if err != nil {
		return p, err
	}
	p.TemChave, p.CriadoEm, p.UltimoEnvioEm = chave.Valid, deUnix(criado), deUnixNulo(ultimo)
	p.Destinatarios, err = s.padroes(p.ID)
	return p, err
}

func (s *Store) padroes(projetoID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT destinatario_id FROM projeto_destinatarios WHERE projeto_id=?`, projetoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) ProjetoPorNome(nome string, agora time.Time) (Projeto, error) {
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO projetos (id, nome, criado_em) VALUES (?,?,?)`, uuid.NewString(), nome, unix(agora)); err != nil {
		return Projeto{}, err
	}
	return s.lerProjeto(`nome=?`, nome)
}

func (s *Store) Projeto(id string) (Projeto, error) { return s.lerProjeto(`id=?`, id) }

func (s *Store) ProjetoPorChave(chave string) (Projeto, error) {
	return s.lerProjeto(`chave_hash=?`, hashChave(chave)) // hash de 256 bits: busca por igualdade não vaza tempo útil
}

func (s *Store) GerarChave(projetoID string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	chave := "nk_" + hex.EncodeToString(b)
	_, err := s.db.Exec(`UPDATE projetos SET chave_hash=? WHERE id=?`, hashChave(chave), projetoID)
	return chave, err
}

func (s *Store) ListarProjetos() ([]Projeto, error) {
	rows, err := s.db.Query(`SELECT id FROM projetos ORDER BY nome`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	out := make([]Projeto, 0, len(ids))
	for _, id := range ids {
		p, err := s.Projeto(id)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) DefinirDestinatariosPadrao(projetoID string, ids []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM projeto_destinatarios WHERE projeto_id=?`, projetoID); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO projeto_destinatarios VALUES (?,?)`, projetoID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) RemoverProjeto(id string) error {
	_, err := s.db.Exec(`DELETE FROM projetos WHERE id=?`, id)
	return err
}
