package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata"

	_ "modernc.org/sqlite"
)

var ErrNaoEncontrado = errors.New("não encontrado")

var Fuso = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return l
}()

type Store struct{ db *sql.DB }

const esquema = `
CREATE TABLE IF NOT EXISTS destinatarios (
  id TEXT PRIMARY KEY,
  nome TEXT NOT NULL UNIQUE COLLATE NOCASE,
  tipo TEXT NOT NULL CHECK (tipo IN ('pessoa','grupo')),
  canal TEXT NOT NULL,
  endereco TEXT NOT NULL,
  pausado INTEGER NOT NULL DEFAULT 0,
  criado_em INTEGER NOT NULL,
  UNIQUE (canal, endereco)
);
CREATE TABLE IF NOT EXISTS codigos_entrada (
  codigo TEXT PRIMARY KEY,
  expira_em INTEGER NOT NULL,
  usado_em INTEGER,
  destinatario_id TEXT REFERENCES destinatarios(id) ON DELETE SET NULL
);
CREATE TABLE IF NOT EXISTS projetos (
  id TEXT PRIMARY KEY,
  nome TEXT NOT NULL UNIQUE,
  chave_hash TEXT UNIQUE,
  criado_em INTEGER NOT NULL,
  ultimo_envio_em INTEGER
);
CREATE TABLE IF NOT EXISTS projeto_destinatarios (
  projeto_id TEXT NOT NULL REFERENCES projetos(id) ON DELETE CASCADE,
  destinatario_id TEXT NOT NULL REFERENCES destinatarios(id) ON DELETE CASCADE,
  PRIMARY KEY (projeto_id, destinatario_id)
);
CREATE TABLE IF NOT EXISTS lembretes (
  id TEXT PRIMARY KEY,
  projeto_id TEXT NOT NULL REFERENCES projetos(id) ON DELETE CASCADE,
  mensagem TEXT NOT NULL,
  tipo TEXT NOT NULL CHECK (tipo IN ('unico','recorrente')),
  quando INTEGER NOT NULL,
  cron TEXT NOT NULL DEFAULT '',
  para TEXT NOT NULL DEFAULT '[]',
  situacao TEXT NOT NULL DEFAULT 'ativo' CHECK (situacao IN ('ativo','concluido','cancelado')),
  criado_em INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS lembretes_vencidos ON lembretes (situacao, quando);
CREATE TABLE IF NOT EXISTS envios (
  id TEXT PRIMARY KEY,
  projeto_id TEXT NOT NULL REFERENCES projetos(id) ON DELETE CASCADE,
  lembrete_id TEXT REFERENCES lembretes(id) ON DELETE SET NULL,
  destinatario_id TEXT NOT NULL REFERENCES destinatarios(id) ON DELETE CASCADE,
  mensagem TEXT NOT NULL,
  situacao TEXT NOT NULL DEFAULT 'pendente' CHECK (situacao IN ('pendente','enviado','falhou')),
  tentativas INTEGER NOT NULL DEFAULT 0,
  erro TEXT NOT NULL DEFAULT '',
  proxima_em INTEGER NOT NULL,
  criado_em INTEGER NOT NULL,
  enviado_em INTEGER
);
CREATE INDEX IF NOT EXISTS envios_fila ON envios (situacao, proxima_em);
`

func Abrir(caminho string) (*Store, error) {
	if dir := filepath.Dir(caminho); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", caminho+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: uma conexão evita "database is locked" entre agendador, robô e HTTP
	if _, err := db.Exec(esquema); err != nil {
		db.Close()
		return nil, fmt.Errorf("criar esquema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func unix(t time.Time) int64 { return t.UTC().Unix() }

func deUnix(n int64) time.Time { return time.Unix(n, 0).In(Fuso) }

func deUnixNulo(n sql.NullInt64) *time.Time {
	if !n.Valid {
		return nil
	}
	t := deUnix(n.Int64)
	return &t
}
