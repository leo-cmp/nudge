package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Destinatario struct {
	ID, Nome, Tipo, Canal, Endereco string
	Pausado                         bool
	CriadoEm                        time.Time
}

const colsDest = `id, nome, tipo, canal, endereco, pausado, criado_em`

func lerDest(sc interface{ Scan(...any) error }) (Destinatario, error) {
	var d Destinatario
	var criado int64
	err := sc.Scan(&d.ID, &d.Nome, &d.Tipo, &d.Canal, &d.Endereco, &d.Pausado, &criado)
	d.CriadoEm = deUnix(criado)
	return d, err
}

func (s *Store) SalvarDestinatarioDoChat(canal, endereco, tipo, nomeSugerido string, agora time.Time) (Destinatario, error) {
	d, err := lerDest(s.db.QueryRow(`SELECT `+colsDest+` FROM destinatarios WHERE canal=? AND endereco=?`, canal, endereco))
	if err == nil {
		_, err = s.db.Exec(`UPDATE destinatarios SET pausado=0 WHERE id=?`, d.ID)
		d.Pausado = false
		return d, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	base := strings.TrimSpace(nomeSugerido)
	if base == "" {
		base = "Chat " + endereco
	}
	nome := base
	for i := 2; ; i++ {
		var n int
		s.db.QueryRow(`SELECT count(*) FROM destinatarios WHERE nome=?`, nome).Scan(&n)
		if n == 0 {
			break
		}
		nome = fmt.Sprintf("%s %d", base, i)
	}
	d = Destinatario{ID: uuid.NewString(), Nome: nome, Tipo: tipo, Canal: canal, Endereco: endereco, CriadoEm: agora}
	_, err = s.db.Exec(`INSERT INTO destinatarios (`+colsDest+`) VALUES (?,?,?,?,?,0,?)`, d.ID, d.Nome, d.Tipo, d.Canal, d.Endereco, unix(agora))
	return d, err
}

func (s *Store) ListarDestinatarios() ([]Destinatario, error) {
	rows, err := s.db.Query(`SELECT ` + colsDest + ` FROM destinatarios ORDER BY nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Destinatario
	for rows.Next() {
		d, err := lerDest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) Destinatario(id string) (Destinatario, error) {
	d, err := lerDest(s.db.QueryRow(`SELECT `+colsDest+` FROM destinatarios WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNaoEncontrado
	}
	return d, err
}

func (s *Store) DestinatariosPorNome(nomes []string) ([]Destinatario, []string, error) {
	var achados []Destinatario
	var faltando []string
	for _, n := range nomes {
		d, err := lerDest(s.db.QueryRow(`SELECT `+colsDest+` FROM destinatarios WHERE nome=?`, strings.TrimSpace(n)))
		if errors.Is(err, sql.ErrNoRows) {
			faltando = append(faltando, n)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		achados = append(achados, d)
	}
	return achados, faltando, nil
}

func (s *Store) RenomearDestinatario(id, nome string) error {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		return errors.New("o nome não pode ficar vazio")
	}
	_, err := s.db.Exec(`UPDATE destinatarios SET nome=? WHERE id=?`, nome, id)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return errors.New("já existe um destinatário com esse nome")
	}
	return err
}

func (s *Store) PausarDestinatario(id string, pausado bool) error {
	_, err := s.db.Exec(`UPDATE destinatarios SET pausado=? WHERE id=?`, pausado, id)
	return err
}

func (s *Store) RemoverDestinatario(id string) error {
	_, err := s.db.Exec(`DELETE FROM destinatarios WHERE id=?`, id)
	return err
}

const letrasCodigo = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func (s *Store) NovoCodigo(agora time.Time) (string, error) {
	for {
		b := make([]byte, 4)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		for i := range b {
			b[i] = letrasCodigo[int(b[i])%len(letrasCodigo)]
		}
		c := string(b)
		_, err := s.db.Exec(`INSERT INTO codigos_entrada (codigo, expira_em) VALUES (?, ?)`, c, unix(agora.Add(30*time.Minute)))
		if err == nil {
			return c, nil
		}
		if !strings.Contains(err.Error(), "UNIQUE") {
			return "", err
		}
	}
}

func (s *Store) UsarCodigo(codigo string, agora time.Time) (bool, error) {
	res, err := s.db.Exec(`UPDATE codigos_entrada SET usado_em=? WHERE codigo=? AND usado_em IS NULL AND expira_em > ?`,
		unix(agora), strings.ToUpper(strings.TrimSpace(codigo)), unix(agora))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) VincularCodigo(codigo, destinatarioID string) error {
	_, err := s.db.Exec(`UPDATE codigos_entrada SET destinatario_id=? WHERE codigo=?`, destinatarioID, strings.ToUpper(codigo))
	return err
}

// DestinatarioDoCodigo devolve o destinatário vinculado ao código, ou ErrNaoEncontrado
// se o código não existe ou venceu sem ser usado.
func (s *Store) DestinatarioDoCodigo(codigo string, agora time.Time) (string, error) {
	var id sql.NullString
	var expira int64
	var usado sql.NullInt64
	err := s.db.QueryRow(`SELECT destinatario_id, expira_em, usado_em FROM codigos_entrada WHERE codigo=?`, strings.ToUpper(codigo)).Scan(&id, &expira, &usado)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !id.Valid && !usado.Valid && expira <= unix(agora)) {
		return "", ErrNaoEncontrado
	}
	return id.String, err
}
