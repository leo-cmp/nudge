# Nudge: servidor único com painel — Plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Transformar o nudge num servidor único na VPS, com projetos, destinatários por palavra-chave, lembretes com cron `L`, histórico de envios, MCP por HTTP, API para código e painel web só do Leo.

**Architecture:** Um binário Go. `store` guarda tudo no SQLite; `nucleo` tem as regras (avisar, lembrar, agendador, tentativas) e fala com os canais pela interface `canal.Canal`; `telegram` é o único canal; `entrada` lê o robô e cadastra destinatários por código; `mcp`, `api` e `painel` são as três portas HTTP sobre o `nucleo`. O painel é HTML do servidor (templates Go + htmx + daisyUI), embutido no binário.

**Tech Stack:** Go 1.22, `modernc.org/sqlite`, `github.com/robfig/cron/v3`, `github.com/google/uuid`, `golang.org/x/crypto/bcrypt`, Tailwind CSS v4.3.5 (executável standalone) + daisyUI v5.8.3 (`daisyui.mjs`), htmx v2.0.11, Docker + Traefik.

**Spec:** `docs/specs/2026-12-23-nudge-servidor-e-painel-design.md`

## Global Constraints

- Todo texto de tela, erro e mensagem em português do Brasil.
- Fuso de toda data e cron: `America/Sao_Paulo`. Datas no banco: inteiro Unix (segundos, UTC).
- Banco novo, sem migração do formato antigo (`reminders` some).
- O modo `npx`/stdio sai inteiro (código, npm, workflow).
- Nenhum erro ou log contém o token do robô.
- Chave de projeto: `nk_` + 64 hex; guardada só como SHA-256 hex.
- Comparação de chaves e senha em tempo constante (`crypto/subtle` / `bcrypt`).
- Painel: largura total, visual corporativo, ações pequenas sempre em modal (`<dialog class="modal">`).
- Variáveis: `NUDGE_URL`, `TELEGRAM_BOT_TOKEN`, `PAINEL_SENHA_HASH`, `MCP_TOKEN` (32+), `SESSAO_SEGREDO` (32+), `DATABASE_URL` (padrão `/data/nudge.db`), `PORT` (padrão `8080`).
- Tentativas de envio: 3 no total, a 2ª 1 min depois da 1ª falha e a 3ª 5 min depois da 2ª.
- Código de entrada: 4 caracteres de `ABCDEFGHJKMNPQRSTUVWXYZ23456789`, vale 30 min, uso único.

**Desvios pequenos da spec (decididos aqui):** `envios.situacao` ganha `pendente` (necessário para as tentativas) e a coluna `proxima_em`; `POST /api/avisar` responde `201 {"envios": N}` (um aviso gera um envio por destinatário, não há um id único); remover projeto apaga os lembretes e o histórico dele (cascata).

## Review Focus

1. Mensagem com `<`, `>`, `&`, aspas e quebra de linha: chega igual no Telegram (HTML escapado), sem erro 400 — teste em Task 4.
2. `quando` sem fuso (`2027-01-31T09:00:00`) vale como horário de São Paulo; `quando` no passado é recusado com "o horário já passou" — teste em Task 4.
3. Telegram fora do ar ou respondendo 429/500: o envio tenta 3 vezes e o erro gravado não tem o token — teste em Task 4.
4. Grupo com o mesmo título de um destinatário existente: o nome ganha " 2" em vez de falhar — teste em Task 2.
5. Código digitado em minúsculas, com espaços extras, ou `/entrar@OutroRobo`: minúsculas e espaços funcionam; outro robô é ignorado — teste em Task 5.

---

## Estrutura de arquivos

| Arquivo | Responsabilidade |
|---|---|
| `cmd/nudge/main.go` | Liga tudo; subcomando `hash-senha`. |
| `internal/config/config.go` | Lê e valida as variáveis. |
| `internal/store/store.go` | Abre o SQLite e cria o esquema. |
| `internal/store/destinatarios.go` | Destinatários e códigos de entrada. |
| `internal/store/projetos.go` | Projetos, chaves e destinatários padrão. |
| `internal/store/lembretes.go` | Lembretes. |
| `internal/store/envios.go` | Envios (histórico e fila de tentativas). |
| `internal/agenda/agenda.go` | Próximo horário de um cron (com `L`) e texto em português. |
| `internal/canal/canal.go` | Interface `Canal`. |
| `internal/telegram/telegram.go` | Cliente da API do robô. |
| `internal/nucleo/nucleo.go` | Avisar, lembrar, listar, cancelar, agendador, tentativas. |
| `internal/entrada/entrada.go` | Lê o robô e trata `/entrar`. |
| `internal/mcp/mcp.go` | MCP Streamable HTTP (JSON-RPC). |
| `internal/api/api.go` | `/api/avisar` e `/api/lembrar`. |
| `internal/painel/auth.go` | Senha, sessão, CSRF, bloqueio de tentativas. |
| `internal/painel/painel.go` | Rotas e telas. |
| `internal/painel/views/*.html` | Templates. |
| `internal/painel/static/htmx.min.js` | htmx versionado. |
| `web/input.css` | Entrada do Tailwind/daisyUI (gera `internal/painel/static/app.css`). |
| `Makefile` | `make css`, `make test`, `make run`. |
| `Dockerfile`, `docker-compose.yml` | Imagem e deploy. |

Somem: `bin/`, `package.json`, `.npmignore`, `internal/db/`, `internal/scheduler/`, `internal/mcp/server.go`, `internal/mcp/stdio.go`, `internal/mcp/tools.go`, `internal/telegram/notifier.go`, `.env.example` (reescrito).

---

### Task 1: Base nova — config, store (esquema) e limpeza do modo antigo

**Files:**
- Delete: `bin/`, `package.json`, `.npmignore`, `internal/db/`, `internal/scheduler/`, `internal/mcp/`, `internal/telegram/notifier.go`
- Rewrite: `internal/config/config.go`, `cmd/nudge/main.go` (provisório, só sobe `/health`), `.env.example`
- Create: `internal/store/store.go`, `internal/store/store_test.go`
- Modify: `.github/workflows/release.yml` (tira Node e npm), `.gitignore`

**Interfaces:**
- Produces: `config.Load() (*config.Config, error)` com campos `URL, Porta, BotToken, SenhaHash, MCPToken, SessaoSegredo, Banco string`; `store.Abrir(caminho string) (*store.Store, error)`; `(*Store).Close() error`; `store.Fuso *time.Location`; `store.ErrNaoEncontrado`.

- [ ] **Step 1: Apagar o modo antigo**

```bash
git rm -r -q bin package.json .npmignore internal/db internal/scheduler internal/mcp internal/telegram/notifier.go
```

No `release.yml`, apague os passos `Setup Node.js` e `Publish to npm` (do `- name: Setup Node.js` até o fim do arquivo).

No `.gitignore`, acrescente:

```
# CSS gerado e binários do Tailwind
internal/painel/static/app.css
.bin/
```

- [ ] **Step 2: Escrever o teste do store**

`internal/store/store_test.go`:

```go
package store

import (
	"path/filepath"
	"testing"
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
```

- [ ] **Step 3: Rodar e ver falhar**

Run: `go test ./internal/store/`
Expected: FAIL (`undefined: Abrir`)

- [ ] **Step 4: Escrever `internal/store/store.go`**

```go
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
```

- [ ] **Step 5: Escrever `internal/config/config.go`**

```go
package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	URL, Porta, BotToken, SenhaHash, MCPToken, SessaoSegredo, Banco string
}

func Load() (*Config, error) {
	c := &Config{
		URL:           strings.TrimRight(env("NUDGE_URL", ""), "/"),
		Porta:         env("PORT", "8080"),
		BotToken:      env("TELEGRAM_BOT_TOKEN", ""),
		SenhaHash:     env("PAINEL_SENHA_HASH", ""),
		MCPToken:      env("MCP_TOKEN", ""),
		SessaoSegredo: env("SESSAO_SEGREDO", ""),
		Banco:         env("DATABASE_URL", "/data/nudge.db"),
	}
	var faltam []string
	for nome, v := range map[string]string{"NUDGE_URL": c.URL, "TELEGRAM_BOT_TOKEN": c.BotToken, "PAINEL_SENHA_HASH": c.SenhaHash} {
		if v == "" {
			faltam = append(faltam, nome)
		}
	}
	for nome, v := range map[string]string{"MCP_TOKEN": c.MCPToken, "SESSAO_SEGREDO": c.SessaoSegredo} {
		if len(v) < 32 {
			faltam = append(faltam, nome+" (32+ caracteres)")
		}
	}
	if len(faltam) > 0 {
		return nil, fmt.Errorf("faltam variáveis: %s", strings.Join(faltam, ", "))
	}
	return c, nil
}

func env(chave, padrao string) string {
	if v := strings.TrimSpace(os.Getenv(chave)); v != "" {
		return v
	}
	return padrao
}
```

- [ ] **Step 6: `cmd/nudge/main.go` provisório**

```go
package main

import (
	"log"
	"net/http"

	"github.com/leomaciel/nudge/internal/config"
	"github.com/leomaciel/nudge/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	s, err := store.Abrir(cfg.Banco)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	log.Fatal(http.ListenAndServe(":"+cfg.Porta, mux))
}
```

`.env.example`:

```
NUDGE_URL=https://nudge.exemplo.com.br
TELEGRAM_BOT_TOKEN=123:abc
# gere com: go run ./cmd/nudge hash-senha
PAINEL_SENHA_HASH=
# 32+ caracteres cada: openssl rand -hex 32
MCP_TOKEN=
SESSAO_SEGREDO=
DATABASE_URL=./data/nudge.db
PORT=8080
```

- [ ] **Step 7: Rodar os testes e o build**

Run: `go vet ./... && go test ./...`
Expected: PASS (só `internal/store`). Não rode `go mod tidy` ainda: ele tiraria `uuid` e `cron`, que voltam nas próximas tasks.

- [ ] **Step 8: Commit**

```bash
git add -A
git commit -m "refactor: base nova do nudge (sem stdio/npm, esquema novo)"
```

---

### Task 2: Store — destinatários, códigos, projetos, lembretes e envios

**Files:**
- Create: `internal/store/destinatarios.go`, `internal/store/projetos.go`, `internal/store/lembretes.go`, `internal/store/envios.go`
- Test: `internal/store/store_test.go` (acrescentar)

**Interfaces:**
- Consumes: `Store`, `unix`, `deUnix`, `deUnixNulo`, `ErrNaoEncontrado` (Task 1).
- Produces (usados por `nucleo`, `entrada`, `painel`):

```go
type Destinatario struct { ID, Nome, Tipo, Canal, Endereco string; Pausado bool; CriadoEm time.Time }
func (s *Store) SalvarDestinatarioDoChat(canal, endereco, tipo, nomeSugerido string, agora time.Time) (Destinatario, error)
func (s *Store) ListarDestinatarios() ([]Destinatario, error)
func (s *Store) Destinatario(id string) (Destinatario, error)
func (s *Store) DestinatariosPorNome(nomes []string) (achados []Destinatario, faltando []string, err error)
func (s *Store) RenomearDestinatario(id, nome string) error
func (s *Store) PausarDestinatario(id string, pausado bool) error
func (s *Store) RemoverDestinatario(id string) error
func (s *Store) NovoCodigo(agora time.Time) (string, error)
func (s *Store) UsarCodigo(codigo string, agora time.Time) (bool, error)
func (s *Store) VincularCodigo(codigo, destinatarioID string) error
func (s *Store) DestinatarioDoCodigo(codigo string) (string, error) // "" enquanto ninguém mandou

type Projeto struct { ID, Nome string; TemChave bool; CriadoEm time.Time; UltimoEnvioEm *time.Time; Destinatarios []string }
func (s *Store) ProjetoPorNome(nome string, agora time.Time) (Projeto, error) // cria se não existe
func (s *Store) Projeto(id string) (Projeto, error)
func (s *Store) ProjetoPorChave(chave string) (Projeto, error)
func (s *Store) GerarChave(projetoID string) (string, error)
func (s *Store) ListarProjetos() ([]Projeto, error)
func (s *Store) DefinirDestinatariosPadrao(projetoID string, ids []string) error
func (s *Store) RemoverProjeto(id string) error

type Lembrete struct { ID, ProjetoID, ProjetoNome, Mensagem, Tipo, Cron, Situacao string; Quando, CriadoEm time.Time; Para []string }
func (s *Store) CriarLembrete(l Lembrete) (string, error)
func (s *Store) LembretesVencidos(agora time.Time) ([]Lembrete, error)
func (s *Store) ConcluirLembrete(id string) error
func (s *Store) ReagendarLembrete(id string, quando time.Time) error
func (s *Store) ListarLembretes(projetoNome, situacao string) ([]Lembrete, error)
func (s *Store) CancelarLembrete(id string) error

type Envio struct { ID, ProjetoID, ProjetoNome, LembreteID, DestinatarioID, DestinatarioNome, Canal, Endereco, Mensagem, Situacao, Erro string; Tentativas int; ProximaEm, CriadoEm time.Time; EnviadoEm *time.Time }
func (s *Store) CriarEnvio(e Envio) error
func (s *Store) EnviosPendentes(agora time.Time) ([]Envio, error)
func (s *Store) MarcarEnviado(id, projetoID string, agora time.Time) error
func (s *Store) MarcarFalha(id string, tentativas int, erro string, proxima *time.Time) error // proxima nil = falhou de vez
func (s *Store) ListarEnvios(projetoNome, situacao string, limite int) ([]Envio, error)
```

- [ ] **Step 1: Escrever os testes**

Acrescente em `internal/store/store_test.go`:

```go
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
```

Troque o bloco de imports do teste por:

```go
import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)
```

- [ ] **Step 2: Rodar e ver falhar**

Run: `go test ./internal/store/`
Expected: FAIL (`undefined: (*Store).SalvarDestinatarioDoChat` etc.)

- [ ] **Step 3: Escrever `internal/store/destinatarios.go`**

```go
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

func (s *Store) DestinatarioDoCodigo(codigo string) (string, error) {
	var id sql.NullString
	err := s.db.QueryRow(`SELECT destinatario_id FROM codigos_entrada WHERE codigo=?`, strings.ToUpper(codigo)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNaoEncontrado
	}
	return id.String, err
}
```

- [ ] **Step 4: Escrever `internal/store/projetos.go`**

```go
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
```

- [ ] **Step 5: Escrever `internal/store/lembretes.go`**

```go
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
```

- [ ] **Step 6: Escrever `internal/store/envios.go`**

```go
package store

import (
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type Envio struct {
	ID, ProjetoID, ProjetoNome, LembreteID, DestinatarioID, DestinatarioNome, Canal, Endereco, Mensagem, Situacao, Erro string
	Tentativas                                                                                                       int
	ProximaEm, CriadoEm                                                                                              time.Time
	EnviadoEm                                                                                                        *time.Time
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

func (s *Store) CriarEnvio(e Envio) error {
	var lembrete any
	if e.LembreteID != "" {
		lembrete = e.LembreteID
	}
	_, err := s.db.Exec(`INSERT INTO envios (id, projeto_id, lembrete_id, destinatario_id, mensagem, proxima_em, criado_em) VALUES (?,?,?,?,?,?,?)`,
		uuid.NewString(), e.ProjetoID, lembrete, e.DestinatarioID, e.Mensagem, unix(e.ProximaEm), unix(e.CriadoEm))
	return err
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
```

- [ ] **Step 7: Rodar os testes**

Run: `go test ./internal/store/ -v`
Expected: PASS nos 5 testes.

- [ ] **Step 8: Commit**

```bash
git add internal/store
git commit -m "feat(store): destinatários, códigos, projetos, lembretes e envios"
```

---

### Task 3: Agenda — próximo horário do cron (com `L`) e texto em português

**Files:**
- Create: `internal/agenda/agenda.go`
- Test: `internal/agenda/agenda_test.go`

**Interfaces:**
- Consumes: `store.Fuso` (Task 1).
- Produces: `agenda.Proximo(expr string, depois time.Time) (time.Time, error)`; `agenda.Validar(expr string) error`; `agenda.Descrever(expr string) string`.

- [ ] **Step 1: Escrever os testes**

```go
package agenda

import (
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/store"
)

func d(a, m, dia, h, min int) time.Time { return time.Date(a, time.Month(m), dia, h, min, 0, 0, store.Fuso) }

func TestUltimoDiaDoMes(t *testing.T) {
	casos := []struct{ depois, quer time.Time }{
		{d(2027, 1, 10, 0, 0), d(2027, 1, 31, 9, 0)},
		{d(2027, 1, 31, 9, 0), d(2027, 2, 28, 9, 0)},
		{d(2028, 2, 1, 0, 0), d(2028, 2, 29, 9, 0)},
		{d(2027, 4, 1, 0, 0), d(2027, 4, 30, 9, 0)},
	}
	for _, c := range casos {
		got, err := Proximo("0 9 L * *", c.depois)
		if err != nil || !got.Equal(c.quer) {
			t.Errorf("depois de %v: %v (%v), queria %v", c.depois, got, err, c.quer)
		}
	}
}

func TestCronComumEFuso(t *testing.T) {
	got, _ := Proximo("30 8 * * 1", d(2027, 1, 10, 0, 0)) // 10/01/2027 é domingo
	if !got.Equal(d(2027, 1, 11, 8, 30)) {
		t.Fatal(got)
	}
	if got.Location() != store.Fuso {
		t.Fatal("fora do fuso de São Paulo")
	}
}

func TestValidar(t *testing.T) {
	for _, ruim := range []string{"", "0 9", "0 9 L * 1", "0 9 5L * *", "x y z w v"} {
		if Validar(ruim) == nil {
			t.Errorf("%q deveria ser inválido", ruim)
		}
	}
	for _, bom := range []string{"@daily", "0 9 L * *", "*/15 * * * *"} {
		if err := Validar(bom); err != nil {
			t.Errorf("%q: %v", bom, err)
		}
	}
}

func TestDescrever(t *testing.T) {
	casos := map[string]string{
		"0 9 L * *":   "todo último dia do mês às 9h",
		"30 8 * * *":  "todo dia às 8h30",
		"0 9 1 * *":   "todo dia 1 às 9h",
		"0 18 * * 5":  "toda sexta às 18h",
		"*/15 * * * *": "cron */15 * * * *",
		"@daily":      "todo dia à meia-noite",
	}
	for expr, quer := range casos {
		if got := Descrever(expr); got != quer {
			t.Errorf("%s: %q, queria %q", expr, got, quer)
		}
	}
}
```

- [ ] **Step 2: Rodar e ver falhar**

Run: `go test ./internal/agenda/`
Expected: FAIL (`undefined: Proximo`)

- [ ] **Step 3: Escrever `internal/agenda/agenda.go`**

```go
package agenda

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/leomaciel/nudge/internal/store"
	"github.com/robfig/cron/v3"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// L no dia do mês vira 28-31 e só vale o dia cujo seguinte é dia 1.
func preparar(expr string) (cron.Schedule, bool, error) {
	campos := strings.Fields(expr)
	ultimo := len(campos) == 5 && campos[2] == "L"
	if ultimo {
		if campos[4] != "*" {
			return nil, false, errors.New("com L no dia do mês, o dia da semana tem que ser *")
		}
		campos[2] = "28-31"
	}
	if strings.Contains(strings.Join(campos, " "), "L") {
		return nil, false, errors.New("L só pode ser o campo dia do mês inteiro")
	}
	sch, err := parser.Parse("CRON_TZ=America/Sao_Paulo " + strings.Join(campos, " "))
	if err != nil {
		return nil, false, fmt.Errorf("cron inválido: %w", err)
	}
	return sch, ultimo, nil
}

func Validar(expr string) error {
	_, _, err := preparar(expr)
	return err
}

func Proximo(expr string, depois time.Time) (time.Time, error) {
	sch, ultimo, err := preparar(expr)
	if err != nil {
		return time.Time{}, err
	}
	t := depois
	for i := 0; i < 400; i++ {
		t = sch.Next(t)
		if t.IsZero() {
			break
		}
		if !ultimo || t.AddDate(0, 0, 1).Day() == 1 {
			return t.In(store.Fuso), nil
		}
	}
	return time.Time{}, errors.New("cron sem próximo horário")
}

var diasSemana = []string{"todo domingo", "toda segunda", "toda terça", "toda quarta", "toda quinta", "toda sexta", "todo sábado"}

func hora(h, m string) (string, bool) {
	hi, e1 := strconv.Atoi(h)
	mi, e2 := strconv.Atoi(m)
	if e1 != nil || e2 != nil {
		return "", false
	}
	if hi == 0 && mi == 0 {
		return "à meia-noite", true
	}
	if mi == 0 {
		return fmt.Sprintf("às %dh", hi), true
	}
	return fmt.Sprintf("às %dh%02d", hi, mi), true
}

func Descrever(expr string) string {
	atalhos := map[string]string{"@daily": "todo dia à meia-noite", "@midnight": "todo dia à meia-noite", "@weekly": "todo domingo à meia-noite", "@monthly": "todo dia 1 à meia-noite", "@hourly": "toda hora"}
	if s, ok := atalhos[expr]; ok {
		return s
	}
	c := strings.Fields(expr)
	if len(c) == 5 && c[3] == "*" {
		if h, ok := hora(c[1], c[0]); ok {
			switch {
			case c[2] == "L" && c[4] == "*":
				return "todo último dia do mês " + h
			case c[2] == "*" && c[4] == "*":
				return "todo dia " + h
			case c[4] == "*":
				if _, err := strconv.Atoi(c[2]); err == nil {
					return "todo dia " + c[2] + " " + h
				}
			case c[2] == "*":
				if n, err := strconv.Atoi(c[4]); err == nil && n >= 0 && n <= 6 {
					return diasSemana[n] + " " + h
				}
			}
		}
	}
	return "cron " + expr
}
```

- [ ] **Step 4: Rodar os testes**

Run: `go test ./internal/agenda/ -v`
Expected: PASS. Se `TestValidar` falhar em `"0 9 5L * *"`, confira que a checagem de `L` roda depois de trocar o campo inteiro `L` por `28-31`.

- [ ] **Step 5: Commit**

```bash
git add internal/agenda
git commit -m "feat(agenda): cron no fuso de São Paulo com L e texto em português"
```

---

### Task 4: Canal, Telegram e núcleo (avisar, lembrar, agendador, tentativas)

**Files:**
- Create: `internal/canal/canal.go`, `internal/telegram/telegram.go`, `internal/telegram/telegram_test.go`, `internal/nucleo/nucleo.go`, `internal/nucleo/nucleo_test.go`

**Interfaces:**
- Consumes: `store.*` (Task 2), `agenda.Proximo/Validar` (Task 3).
- Produces:

```go
// canal
type Canal interface { Enviar(ctx context.Context, endereco, texto string) error }

// telegram
type Cliente struct { Token, Base string; HTTP *http.Client }
func Novo(token string) *Cliente
func (c *Cliente) Enviar(ctx context.Context, endereco, texto string) error // parse_mode HTML
func (c *Cliente) Eu(ctx context.Context) (usuario, nome string, err error)
func (c *Cliente) DefinirNome(ctx context.Context, nome string) error
func (c *Cliente) Atualizacoes(ctx context.Context, offset int64, esperaSeg int) ([]Atualizacao, error)
type Atualizacao struct { UpdateID int64 `json:"update_id"`; Message *Mensagem `json:"message"` }
type Mensagem struct { Text string `json:"text"`; Chat Chat `json:"chat"` }
type Chat struct { ID int64 `json:"id"`; Type, Title, FirstName, LastName string } // tags json snake_case

// nucleo
type ErroUsuario struct{ Msg string }
type Nucleo struct { S *store.Store; Canais map[string]canal.Canal; Agora func() time.Time }
func (n *Nucleo) Projeto(nome string) (store.Projeto, error)
func (n *Nucleo) Avisar(p store.Projeto, mensagem string, para []string) (int, error)
func (n *Nucleo) Lembrar(p store.Projeto, mensagem, quando, cron string, para []string) (store.Lembrete, error)
func (n *Nucleo) Cancelar(id string) error
func (n *Nucleo) Testar(destinatarioID string) error
func (n *Nucleo) Tick()
func Formatar(projeto, mensagem string) string
```

- [ ] **Step 1: `internal/canal/canal.go`**

```go
package canal

import "context"

// Canal manda um texto para um endereço (no Telegram, o chat_id). Novos canais (Zap, WAHA) implementam isto.
type Canal interface {
	Enviar(ctx context.Context, endereco, texto string) error
}
```

- [ ] **Step 2: Teste do cliente Telegram**

`internal/telegram/telegram_test.go`:

```go
package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnviarUsaHTMLENaoVazaToken(t *testing.T) {
	var corpo map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/botSEGREDO/sendMessage") {
			t.Errorf("caminho %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&corpo)
		w.WriteHeader(429)
		w.Write([]byte(`{"ok":false,"description":"Too Many Requests"}`))
	}))
	defer srv.Close()
	c := Novo("SEGREDO")
	c.Base = srv.URL
	err := c.Enviar(context.Background(), "42", "<b>x</b>")
	if err == nil || strings.Contains(err.Error(), "SEGREDO") || !strings.Contains(err.Error(), "429") {
		t.Fatalf("erro: %v", err)
	}
	if corpo["parse_mode"] != "HTML" || corpo["chat_id"] != "42" {
		t.Fatalf("corpo: %v", corpo)
	}
}
```

- [ ] **Step 3: Rodar e ver falhar**

Run: `go test ./internal/telegram/`
Expected: FAIL (`undefined: Novo`)

- [ ] **Step 4: Escrever `internal/telegram/telegram.go`**

```go
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Cliente struct {
	Token, Base string
	HTTP        *http.Client
}

func Novo(token string) *Cliente {
	return &Cliente{Token: token, Base: "https://api.telegram.org", HTTP: &http.Client{Timeout: 40 * time.Second}}
}

type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type Mensagem struct {
	Text string `json:"text"`
	Chat Chat   `json:"chat"`
}

type Atualizacao struct {
	UpdateID int64     `json:"update_id"`
	Message  *Mensagem `json:"message"`
}

// chamar nunca devolve a URL no erro: ela leva o token.
func (c *Cliente) chamar(ctx context.Context, metodo string, corpo, saida any) error {
	b, _ := json.Marshal(corpo)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/bot"+c.Token+"/"+metodo, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("telegram %s: requisição inválida", metodo)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s: sem conexão", metodo)
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if !r.OK {
		return fmt.Errorf("telegram %s: %d %s", metodo, resp.StatusCode, r.Description)
	}
	if saida != nil {
		return json.Unmarshal(r.Result, saida)
	}
	return nil
}

func (c *Cliente) Enviar(ctx context.Context, endereco, texto string) error {
	return c.chamar(ctx, "sendMessage", map[string]any{"chat_id": endereco, "text": texto, "parse_mode": "HTML"}, nil)
}

func (c *Cliente) Eu(ctx context.Context) (string, string, error) {
	var eu struct {
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
	}
	err := c.chamar(ctx, "getMe", map[string]any{}, &eu)
	return eu.Username, eu.FirstName, err
}

func (c *Cliente) DefinirNome(ctx context.Context, nome string) error {
	return c.chamar(ctx, "setMyName", map[string]any{"name": nome}, nil)
}

func (c *Cliente) Atualizacoes(ctx context.Context, offset int64, esperaSeg int) ([]Atualizacao, error) {
	var ups []Atualizacao
	err := c.chamar(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": esperaSeg, "allowed_updates": []string{"message"}}, &ups)
	return ups, err
}
```

- [ ] **Step 5: Rodar o teste do Telegram**

Run: `go test ./internal/telegram/ -v`
Expected: PASS

- [ ] **Step 6: Testes do núcleo**

`internal/nucleo/nucleo_test.go`:

```go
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
	if n, err := c.n.Avisar(c.p, "a < b & \"c\"\nfim", nil); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if len(c.cf.enviados) != 1 || c.cf.enviados[0] != "1|<b>fipe</b>\na &lt; b &amp; &#34;c&#34;\nfim" {
		t.Fatalf("%q", c.cf.enviados)
	}
}

func TestAvisarSemDestinatarioOuNomeErrado(t *testing.T) {
	c := montar(t)
	vazio, _ := c.n.Projeto("outro")
	var eu *ErroUsuario
	if _, err := c.n.Avisar(vazio, "x", nil); !errors.As(err, &eu) || !strings.Contains(eu.Msg, "não tem destinatários") {
		t.Fatal(err)
	}
	if _, err := c.n.Avisar(c.p, "x", []string{"Fulano"}); !errors.As(err, &eu) || !strings.Contains(eu.Msg, "Leo") {
		t.Fatal("deveria listar os nomes válidos:", err)
	}
}

func TestPausadoEhPulado(t *testing.T) {
	c := montar(t)
	c.n.S.PausarDestinatario(c.leo.ID, true)
	if n, _ := c.n.Avisar(c.p, "x", nil); n != 0 || len(c.cf.enviados) != 0 {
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
```

- [ ] **Step 7: Rodar e ver falhar**

Run: `go test ./internal/nucleo/`
Expected: FAIL (`undefined: Nucleo`)

- [ ] **Step 8: Escrever `internal/nucleo/nucleo.go`**

```go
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

func (n *Nucleo) enfileirar(p store.Projeto, lembreteID, mensagem string, dests []store.Destinatario) (int, error) {
	agora, criados := n.Agora(), 0
	for _, d := range dests {
		if d.Pausado {
			continue
		}
		if err := n.S.CriarEnvio(store.Envio{ProjetoID: p.ID, LembreteID: lembreteID, DestinatarioID: d.ID, Mensagem: mensagem, ProximaEm: agora, CriadoEm: agora}); err != nil {
			return criados, err
		}
		criados++
	}
	return criados, nil
}

func (n *Nucleo) Avisar(p store.Projeto, mensagem string, para []string) (int, error) {
	if strings.TrimSpace(mensagem) == "" {
		return 0, erro("a mensagem está vazia")
	}
	dests, err := n.destinos(p, para)
	if err != nil {
		return 0, err
	}
	criados, err := n.enfileirar(p, "", mensagem, dests)
	if err != nil {
		return criados, err
	}
	n.mu.Lock()
	n.processarFila()
	n.mu.Unlock()
	return criados, nil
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
}
```

- [ ] **Step 9: Rodar os testes**

Run: `go test ./internal/... -v`
Expected: PASS em todos. Em `TestTresTentativas`, a 2ª tentativa sai em `agora+1min` e a 3ª em `+5min`: os `c.agora = ...` do teste andam exatamente isso.

- [ ] **Step 10: Commit**

```bash
git add internal/canal internal/telegram internal/nucleo
git commit -m "feat(nucleo): avisar, lembrar, agendador e 3 tentativas pelo Telegram"
```

---

### Task 5: Entrada por palavra-chave (`/entrar`)

**Files:**
- Create: `internal/entrada/entrada.go`, `internal/entrada/entrada_test.go`

**Interfaces:**
- Consumes: `telegram.Cliente`, `telegram.Mensagem`, `store.UsarCodigo/SalvarDestinatarioDoChat/VincularCodigo`.
- Produces: `entrada.Tratar(ctx, resp Respondedor, s *store.Store, usuarioRobo string, m telegram.Mensagem, agora time.Time) error`; `entrada.Rodar(ctx context.Context, tg *telegram.Cliente, s *store.Store, agora func() time.Time)`; `type Respondedor interface{ Enviar(ctx context.Context, endereco, texto string) error }`.

- [ ] **Step 1: Testes**

```go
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
	id, _ := s.DestinatarioDoCodigo(c)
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
	id, _ = s.DestinatarioDoCodigo(c2)
	if d, _ := s.Destinatario(id); d.Nome != "Leo Maciel" || d.Tipo != "pessoa" {
		t.Fatalf("%+v", d)
	}
}

func lower(s string) string { return strings.ToLower(s) }
```


- [ ] **Step 2: Rodar e ver falhar**

Run: `go test ./internal/entrada/`
Expected: FAIL (`undefined: Tratar`)

- [ ] **Step 3: Escrever `internal/entrada/entrada.go`**

```go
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
```

- [ ] **Step 4: Rodar os testes**

Run: `go test ./internal/entrada/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/entrada
git commit -m "feat(entrada): cadastro de destinatário por /entrar com código"
```

---

### Task 6: MCP por HTTP e API para código

**Files:**
- Create: `internal/mcp/mcp.go`, `internal/mcp/mcp_test.go`, `internal/api/api.go`, `internal/api/api_test.go`

**Interfaces:**
- Consumes: `nucleo.Nucleo` (Task 4), `agenda.Descrever` (Task 3), `store.ProjetoPorChave`.
- Produces: `mcp.Handler(n *nucleo.Nucleo, token string) http.Handler` (montado em `/mcp`); `api.Handler(n *nucleo.Nucleo) http.Handler` (montado em `/api/`); `func Bearer(r *http.Request) string` em `api` (reusado por `mcp`).

- [ ] **Step 1: Testes do MCP**

`internal/mcp/mcp_test.go`:

```go
package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/store"
)

type nada struct{}

func (nada) Enviar(context.Context, string, string) error { return nil }

const tok = "t0123456789012345678901234567890123"

func chamar(t *testing.T, h http.Handler, auth, corpo string) (int, map[string]any) {
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(corpo))
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestMCP(t *testing.T) {
	s, _ := store.Abrir(filepath.Join(t.TempDir(), "n.db"))
	defer s.Close()
	agora := time.Date(2027, 1, 10, 12, 0, 0, 0, store.Fuso)
	n := &nucleo.Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": nada{}}, Agora: func() time.Time { return agora }}
	d, _ := s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", agora)
	h := Handler(n, tok)

	if code, _ := chamar(t, h, "errado", `{}`); code != 401 {
		t.Fatal("sem token certo deveria dar 401")
	}
	_, out := chamar(t, h, tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if out["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatal(out)
	}
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if len(out["result"].(map[string]any)["tools"].([]any)) != 5 {
		t.Fatal(out)
	}
	// projeto novo criado pelo MCP, com para pelo nome
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"lembrar","arguments":{"projeto":"fipe","mensagem":"rodar coleta","cron":"0 9 L * *","para":["Leo"]}}}`)
	res := out["result"].(map[string]any)
	if res["isError"] == true || !strings.Contains(res["content"].([]any)[0].(map[string]any)["text"].(string), "todo último dia do mês às 9h") {
		t.Fatal(out)
	}
	if _, err := s.ProjetoPorNome("fipe", agora); err != nil {
		t.Fatal(err)
	}
	// nome desconhecido vira isError com a lista
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"avisar","arguments":{"projeto":"fipe","mensagem":"x","para":["Fulano"]}}}`)
	if out["result"].(map[string]any)["isError"] != true {
		t.Fatal(out)
	}
	// notificação não tem resposta
	if code, _ := chamar(t, h, tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Fatal(code)
	}
	_ = d
}
```

- [ ] **Step 2: Testes da API**

`internal/api/api_test.go`:

```go
package api

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/store"
)

type nada struct{}

func (nada) Enviar(context.Context, string, string) error { return nil }

func TestAPI(t *testing.T) {
	s, _ := store.Abrir(filepath.Join(t.TempDir(), "n.db"))
	defer s.Close()
	agora := time.Date(2027, 1, 10, 12, 0, 0, 0, store.Fuso)
	n := &nucleo.Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": nada{}}, Agora: func() time.Time { return agora }}
	p, _ := n.Projeto("fipe")
	d, _ := s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", agora)
	s.DefinirDestinatariosPadrao(p.ID, []string{d.ID})
	chave, _ := s.GerarChave(p.ID)
	h := Handler(n)

	req := func(caminho, auth, corpo string) (int, string) {
		r := httptest.NewRequest("POST", caminho, strings.NewReader(corpo))
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := req("/api/avisar", "nk_errada", `{"mensagem":"x"}`); code != 401 {
		t.Fatal(code)
	}
	if code, body := req("/api/avisar", chave, `{"mensagem":"Nova referência"}`); code != 201 || !strings.Contains(body, `"envios":1`) {
		t.Fatal(code, body)
	}
	if code, body := req("/api/lembrar", chave, `{"mensagem":"x","quando":"2027-01-11T09:00:00"}`); code != 201 || !strings.Contains(body, `"id"`) {
		t.Fatal(code, body)
	}
	if code, body := req("/api/lembrar", chave, `{"mensagem":"x"}`); code != 400 || !strings.Contains(body, "erro") {
		t.Fatal(code, body)
	}
}
```

- [ ] **Step 3: Rodar e ver falhar**

Run: `go test ./internal/mcp/ ./internal/api/`
Expected: FAIL (`undefined: Handler`)

- [ ] **Step 4: Escrever `internal/api/api.go`**

```go
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/store"
)

func Bearer(r *http.Request) string {
	return strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
}

type pedido struct {
	Mensagem string   `json:"mensagem"`
	Quando   string   `json:"quando"`
	Cron     string   `json:"cron"`
	Para     []string `json:"para"`
}

func responder(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func falha(w http.ResponseWriter, err error) {
	var eu *nucleo.ErroUsuario
	if errors.As(err, &eu) {
		responder(w, 400, map[string]string{"erro": eu.Msg})
		return
	}
	responder(w, 500, map[string]string{"erro": "erro interno"})
}

func Handler(n *nucleo.Nucleo) http.Handler {
	mux := http.NewServeMux()
	comProjeto := func(f func(http.ResponseWriter, store.Projeto, pedido)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			chave := Bearer(r)
			p, err := n.S.ProjetoPorChave(chave)
			if !strings.HasPrefix(chave, "nk_") || err != nil {
				responder(w, 401, map[string]string{"erro": "chave do projeto inválida"})
				return
			}
			var ped pedido
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ped); err != nil {
				responder(w, 400, map[string]string{"erro": "JSON inválido"})
				return
			}
			f(w, p, ped)
		}
	}
	mux.Handle("POST /api/avisar", comProjeto(func(w http.ResponseWriter, p store.Projeto, ped pedido) {
		qtd, err := n.Avisar(p, ped.Mensagem, ped.Para)
		if err != nil {
			falha(w, err)
			return
		}
		responder(w, 201, map[string]int{"envios": qtd})
	}))
	mux.Handle("POST /api/lembrar", comProjeto(func(w http.ResponseWriter, p store.Projeto, ped pedido) {
		l, err := n.Lembrar(p, ped.Mensagem, ped.Quando, ped.Cron, ped.Para)
		if err != nil {
			falha(w, err)
			return
		}
		responder(w, 201, map[string]string{"id": l.ID})
	}))
	return mux
}
```

- [ ] **Step 5: Escrever `internal/mcp/mcp.go`**

```go
package mcp

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/leomaciel/nudge/internal/agenda"
	"github.com/leomaciel/nudge/internal/api"
	"github.com/leomaciel/nudge/internal/nucleo"
)

type rpc struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func prop(tipo, desc string) map[string]any { return map[string]any{"type": tipo, "description": desc} }

var para = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Nomes dos destinatários (ferramenta destinatarios). Vazio = padrões do projeto."}
var projeto = prop("string", "Nome da pasta/repo do projeto, em minúsculas (ex.: fipe).")

var ferramentas = []map[string]any{
	{"name": "avisar", "description": "Manda agora uma mensagem no Telegram.", "inputSchema": map[string]any{"type": "object", "required": []string{"projeto", "mensagem"},
		"properties": map[string]any{"projeto": projeto, "mensagem": prop("string", "Texto do aviso."), "para": para}}},
	{"name": "lembrar", "description": "Agenda um lembrete: único (quando) ou recorrente (cron, 5 campos, fuso America/Sao_Paulo; L no dia do mês = último dia). Informe exatamente um dos dois. Se o usuário não disse a hora, pergunte antes.", "inputSchema": map[string]any{"type": "object", "required": []string{"projeto", "mensagem"},
		"properties": map[string]any{"projeto": projeto, "mensagem": prop("string", "Texto do lembrete."), "quando": prop("string", "ISO-8601; sem fuso vale São Paulo. Ex.: 2027-01-31T09:00:00"), "cron": prop("string", "Ex.: '0 9 L * *' = todo último dia do mês às 9h"), "para": para}}},
	{"name": "listar", "description": "Lista lembretes com o próximo envio.", "inputSchema": map[string]any{"type": "object",
		"properties": map[string]any{"projeto": prop("string", "Filtra por projeto."), "situacao": map[string]any{"type": "string", "enum": []string{"ativo", "concluido", "cancelado", "todos"}}}}},
	{"name": "cancelar", "description": "Cancela um lembrete ativo pelo id.", "inputSchema": map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{"id": prop("string", "Id do lembrete.")}}},
	{"name": "destinatarios", "description": "Lista os nomes dos destinatários cadastrados.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
}

type args struct {
	Projeto, Mensagem, Quando, Cron, Situacao, ID string
	Para                                          []string
}

func executar(n *nucleo.Nucleo, nome string, a args) (string, error) {
	switch nome {
	case "avisar", "lembrar":
		p, err := n.Projeto(a.Projeto)
		if err != nil {
			return "", err
		}
		if nome == "avisar" {
			qtd, err := n.Avisar(p, a.Mensagem, a.Para)
			return fmt.Sprintf("Aviso enviado para %d destinatário(s).", qtd), err
		}
		l, err := n.Lembrar(p, a.Mensagem, a.Quando, a.Cron, a.Para)
		if err != nil {
			return "", err
		}
		quando := l.Quando.Format("02/01/2006 15:04")
		if l.Cron != "" {
			return fmt.Sprintf("Lembrete %s criado: %s. Próximo envio: %s.", l.ID, agenda.Descrever(l.Cron), quando), nil
		}
		return fmt.Sprintf("Lembrete %s criado para %s.", l.ID, quando), nil
	case "listar":
		ls, err := n.S.ListarLembretes(strings.ToLower(a.Projeto), a.Situacao)
		if err != nil || len(ls) == 0 {
			return "Nenhum lembrete.", err
		}
		var b strings.Builder
		for _, l := range ls {
			rec := "único"
			if l.Cron != "" {
				rec = agenda.Descrever(l.Cron)
			}
			fmt.Fprintf(&b, "- %s [%s] %s — %s, próximo %s (%s)\n", l.ID, l.ProjetoNome, l.Mensagem, rec, l.Quando.Format("02/01/2006 15:04"), l.Situacao)
		}
		return b.String(), nil
	case "cancelar":
		return "Lembrete cancelado.", n.Cancelar(a.ID)
	case "destinatarios":
		ds, err := n.S.ListarDestinatarios()
		if err != nil || len(ds) == 0 {
			return "Nenhum destinatário. Cadastre no painel.", err
		}
		nomes := make([]string, len(ds))
		for i, d := range ds {
			nomes[i] = d.Nome
		}
		return strings.Join(nomes, "\n"), nil
	}
	return "", &nucleo.ErroUsuario{Msg: "ferramenta desconhecida: " + nome}
}

func Handler(n *nucleo.Nucleo, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(api.Bearer(r)), []byte(token)) != 1 {
			http.Error(w, "não autorizado", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "só POST", http.StatusMethodNotAllowed)
			return
		}
		var req rpc
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "JSON inválido", http.StatusBadRequest)
			return
		}
		if len(req.ID) == 0 { // notificação
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		var rpcErr map[string]any
		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			json.Unmarshal(req.Params, &p)
			if p.ProtocolVersion == "" {
				p.ProtocolVersion = "2025-06-18"
			}
			result = map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "nudge", "version": "2.0.0"}}
		case "ping":
			result = map[string]any{}
		case "tools/list":
			result = map[string]any{"tools": ferramentas}
		case "tools/call":
			var p struct {
				Name      string `json:"name"`
				Arguments args   `json:"arguments"`
			}
			json.Unmarshal(req.Params, &p)
			texto, err := executar(n, p.Name, p.Arguments)
			erro := false
			if err != nil {
				var eu *nucleo.ErroUsuario
				if errors.As(err, &eu) {
					texto = eu.Msg
				} else {
					texto = "erro interno"
				}
				erro = true
			}
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": texto}}, "isError": erro}
		default:
			rpcErr = map[string]any{"code": -32601, "message": "método não suportado: " + req.Method}
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if rpcErr != nil {
			resp["error"] = rpcErr
		} else {
			resp["result"] = result
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})
}
```

Nota: `args` decodifica `projeto`, `mensagem` etc. porque `encoding/json` casa nomes sem diferenciar maiúsculas.

- [ ] **Step 6: Rodar os testes**

Run: `go test ./internal/mcp/ ./internal/api/ -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/mcp internal/api
git commit -m "feat: MCP por HTTP e API /api/avisar e /api/lembrar"
```

---

### Task 7: Painel — login, sessão, CSRF e as telas

**Files:**
- Create: `internal/painel/auth.go`, `internal/painel/painel.go`, `internal/painel/painel_test.go`, `internal/painel/views/layout.html`, `internal/painel/views/entrar.html`, `internal/painel/views/agendamentos.html`, `internal/painel/views/historico.html`, `internal/painel/views/destinatarios.html`, `internal/painel/views/codigo.html`, `internal/painel/views/projetos.html`, `internal/painel/views/ajustes.html`, `internal/painel/static/htmx.min.js`, `web/input.css`, `Makefile`

**Interfaces:**
- Consumes: `nucleo.Nucleo`, `store.*`, `agenda.Descrever`, `telegram.Cliente.Eu/DefinirNome`.
- Produces: `painel.Novo(n *nucleo.Nucleo, tg Robo, senhaHash, segredo string) http.Handler`; `type Robo interface { Eu(ctx) (string, string, error); DefinirNome(ctx, string) error }`.

- [ ] **Step 1: Baixar htmx e preparar o CSS**

```bash
mkdir -p internal/painel/static web
curl -sSfL -o internal/painel/static/htmx.min.js https://unpkg.com/htmx.org@2.0.11/dist/htmx.min.js
```

`web/input.css`:

```css
@import "tailwindcss";
@source "../internal/painel/views";
@source not "../.bin";
@plugin "../.bin/daisyui.mjs" {
  themes: corporate --default;
}
```

`Makefile`:

```make
TAILWIND=v4.3.5
DAISY=v5.8.3

.bin/tailwindcss:
	mkdir -p .bin
	curl -sSfL -o .bin/tailwindcss https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND)/tailwindcss-linux-x64
	chmod +x .bin/tailwindcss
	curl -sSfL -o .bin/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISY)/daisyui.mjs

css: .bin/tailwindcss
	.bin/tailwindcss -i web/input.css -o internal/painel/static/app.css --minify

test:
	go test ./...

run: css
	set -a; . ./.env; set +a; go run ./cmd/nudge
```

Run: `make css && ls -la internal/painel/static/`
Expected: `app.css` e `htmx.min.js` existem.

- [ ] **Step 2: Testes do painel**

`internal/painel/painel_test.go`:

```go
package painel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type robo struct{ nome string }

func (r *robo) Eu(context.Context) (string, string, error)       { return "NudgeBot", r.nome, nil }
func (r *robo) DefinirNome(_ context.Context, n string) error { r.nome = n; return nil }

type nada struct{}

func (nada) Enviar(context.Context, string, string) error { return nil }

func montar(t *testing.T) (http.Handler, *store.Store) {
	s, _ := store.Abrir(filepath.Join(t.TempDir(), "n.db"))
	t.Cleanup(func() { s.Close() })
	n := &nucleo.Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": nada{}}, Agora: time.Now}
	hash, _ := bcrypt.GenerateFromPassword([]byte("senha-certa"), bcrypt.MinCost)
	return Novo(n, &robo{nome: "iAgent"}, string(hash), strings.Repeat("s", 32)), s
}

func entrar(h http.Handler, senha, ip string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/entrar", strings.NewReader(url.Values{"senha": {senha}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Real-Ip", ip)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSemSessaoVaiParaEntrar(t *testing.T) {
	h, _ := montar(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 303 || w.Header().Get("Location") != "/entrar" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestLoginEBloqueio(t *testing.T) {
	h, _ := montar(t)
	for i := 0; i < 5; i++ {
		if w := entrar(h, "errada", "1.1.1.1"); w.Code != 200 || !strings.Contains(w.Body.String(), "Senha incorreta") {
			t.Fatal(i, w.Code)
		}
	}
	if w := entrar(h, "senha-certa", "1.1.1.1"); !strings.Contains(w.Body.String(), "Muitas tentativas") {
		t.Fatal("deveria bloquear", w.Body.String())
	}
	w := entrar(h, "senha-certa", "2.2.2.2")
	if w.Code != 303 || len(w.Result().Cookies()) == 0 || !w.Result().Cookies()[0].HttpOnly {
		t.Fatal("outro IP deveria entrar", w.Code)
	}
}

func TestPostSemCSRFRecusado(t *testing.T) {
	h, s := montar(t)
	cookie := entrar(h, "senha-certa", "3.3.3.3").Result().Cookies()[0]
	d, _ := s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", time.Now())
	r := httptest.NewRequest("POST", "/destinatarios/"+d.ID+"/remover", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	r = httptest.NewRequest("GET", "/destinatarios", nil)
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Leo") || !strings.Contains(w.Body.String(), `name="csrf"`) {
		t.Fatal(w.Code)
	}
}

func TestTelasAbrem(t *testing.T) {
	h, _ := montar(t)
	cookie := entrar(h, "senha-certa", "4.4.4.4").Result().Cookies()[0]
	for _, p := range []string{"/", "/historico", "/destinatarios", "/projetos", "/ajustes"} {
		r := httptest.NewRequest("GET", p, nil)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
	}
}
```

Run: `go get golang.org/x/crypto@v0.31.0 && go test ./internal/painel/`
Expected: FAIL (`undefined: Novo`)

- [ ] **Step 3: Escrever `internal/painel/auth.go`**

```go
package painel

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cookieSessao = "nudge_sessao"

type auth struct {
	segredo []byte
	mu      sync.Mutex
	erros   map[string][]time.Time
}

func (a *auth) assinar(s string) string {
	m := hmac.New(sha256.New, a.segredo)
	m.Write([]byte(s))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *auth) novaSessao(w http.ResponseWriter) {
	exp := strconv.FormatInt(time.Now().Add(30*24*time.Hour).Unix(), 10)
	http.SetCookie(w, &http.Cookie{Name: cookieSessao, Value: exp + "." + a.assinar("sessao."+exp), Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600})
}

// sessao devolve o exp da sessão válida ou "".
func (a *auth) sessao(r *http.Request) string {
	c, err := r.Cookie(cookieSessao)
	if err != nil {
		return ""
	}
	exp, sig, ok := strings.Cut(c.Value, ".")
	n, err := strconv.ParseInt(exp, 10, 64)
	if !ok || err != nil || time.Now().Unix() > n || !hmac.Equal([]byte(sig), []byte(a.assinar("sessao."+exp))) {
		return ""
	}
	return exp
}

func (a *auth) csrf(exp string) string { return a.assinar("csrf." + exp) }

func ip(r *http.Request) string {
	if v := r.Header.Get("X-Real-Ip"); v != "" { // Traefik preenche
		return v
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}

func (a *auth) bloqueado(ipr string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	corte := time.Now().Add(-15 * time.Minute)
	var recentes []time.Time
	for _, t := range a.erros[ipr] {
		if t.After(corte) {
			recentes = append(recentes, t)
		}
	}
	a.erros[ipr] = recentes
	return len(recentes) >= 5
}

func (a *auth) errou(ipr string) {
	a.mu.Lock()
	a.erros[ipr] = append(a.erros[ipr], time.Now())
	a.mu.Unlock()
}
```

- [ ] **Step 4: Escrever `internal/painel/painel.go`**

```go
package painel

import (
	"context"
	"crypto/hmac"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/leomaciel/nudge/internal/agenda"
	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/store"
	"golang.org/x/crypto/bcrypt"
)

//go:embed views/*.html
var views embed.FS

//go:embed static
var static embed.FS

type Robo interface {
	Eu(ctx context.Context) (string, string, error)
	DefinirNome(ctx context.Context, nome string) error
}

type painel struct {
	n     *nucleo.Nucleo
	robo  Robo
	hash  []byte
	a     *auth
	telas map[string]*template.Template
}

var funcs = template.FuncMap{
	"dataHora": func(t time.Time) string { return t.In(store.Fuso).Format("02/01/2006 15:04") },
	"dataHoraP": func(t *time.Time) string {
		if t == nil {
			return "—"
		}
		return t.In(store.Fuso).Format("02/01/2006 15:04")
	},
	"recorrencia": func(l store.Lembrete) string {
		if l.Cron == "" {
			return "único"
		}
		return agenda.Descrever(l.Cron)
	},
	"tem": func(ids []string, id string) bool {
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	},
}

func Novo(n *nucleo.Nucleo, robo Robo, senhaHash, segredo string) http.Handler {
	p := &painel{n: n, robo: robo, hash: []byte(senhaHash), a: &auth{segredo: []byte(segredo), erros: map[string][]time.Time{}}, telas: map[string]*template.Template{}}
	for _, t := range []string{"entrar", "agendamentos", "historico", "destinatarios", "projetos", "ajustes"} {
		p.telas[t] = template.Must(template.New("").Funcs(funcs).ParseFS(views, "views/layout.html", "views/"+t+".html"))
	}
	p.telas["codigo"] = template.Must(template.New("").Funcs(funcs).ParseFS(views, "views/codigo.html"))

	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))
	mux.HandleFunc("GET /entrar", func(w http.ResponseWriter, r *http.Request) { p.render(w, "entrar", "", map[string]any{}) })
	mux.HandleFunc("POST /entrar", p.entrar)

	g := func(padrao string, f func(http.ResponseWriter, *http.Request, string)) { mux.HandleFunc(padrao, p.logado(f)) }
	g("POST /sair", func(w http.ResponseWriter, r *http.Request, _ string) {
		http.SetCookie(w, &http.Cookie{Name: cookieSessao, Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
	})
	g("GET /{$}", p.agendamentos)
	g("POST /lembretes/{id}/cancelar", func(w http.ResponseWriter, r *http.Request, _ string) {
		p.n.Cancelar(r.PathValue("id"))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	g("GET /historico", p.historico)
	g("GET /destinatarios", p.destinatarios)
	g("POST /destinatarios/codigo", p.novoCodigo)
	g("GET /destinatarios/codigo/{codigo}", p.verCodigo)
	g("POST /destinatarios/{id}/renomear", p.acaoDest(func(id string, r *http.Request) error { return p.n.S.RenomearDestinatario(id, r.FormValue("nome")) }))
	g("POST /destinatarios/{id}/pausar", p.acaoDest(func(id string, r *http.Request) error { return p.n.S.PausarDestinatario(id, r.FormValue("pausado") == "1") }))
	g("POST /destinatarios/{id}/remover", p.acaoDest(func(id string, _ *http.Request) error { return p.n.S.RemoverDestinatario(id) }))
	g("POST /destinatarios/{id}/testar", p.acaoDest(func(id string, _ *http.Request) error { return p.n.Testar(id) }))
	g("GET /projetos", p.projetos)
	g("POST /projetos/{id}/destinatarios", func(w http.ResponseWriter, r *http.Request, _ string) {
		r.ParseForm()
		p.n.S.DefinirDestinatariosPadrao(r.PathValue("id"), r.Form["destinatario"])
		http.Redirect(w, r, "/projetos", http.StatusSeeOther)
	})
	g("POST /projetos/{id}/chave", p.gerarChave)
	g("POST /projetos/{id}/remover", func(w http.ResponseWriter, r *http.Request, _ string) {
		p.n.S.RemoverProjeto(r.PathValue("id"))
		http.Redirect(w, r, "/projetos", http.StatusSeeOther)
	})
	g("GET /ajustes", p.ajustes)
	g("POST /ajustes/nome", func(w http.ResponseWriter, r *http.Request, exp string) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if err := p.robo.DefinirNome(ctx, r.FormValue("nome")); err != nil {
			p.ajustesCom(w, exp, err.Error())
			return
		}
		http.Redirect(w, r, "/ajustes", http.StatusSeeOther)
	})
	return mux
}

func (p *painel) render(w http.ResponseWriter, tela, exp string, dados map[string]any) {
	dados["Tela"] = tela
	if exp != "" {
		dados["CSRF"] = p.a.csrf(exp)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	nome := "layout"
	if tela == "codigo" {
		nome = "codigo"
	}
	if err := p.telas[tela].ExecuteTemplate(w, nome, dados); err != nil {
		log.Printf("painel %s: %v", tela, err)
	}
}

func (p *painel) logado(f func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		exp := p.a.sessao(r)
		if exp == "" {
			http.Redirect(w, r, "/entrar", http.StatusSeeOther)
			return
		}
		if r.Method == http.MethodPost {
			tok := r.FormValue("csrf")
			if tok == "" {
				tok = r.Header.Get("X-CSRF")
			}
			if !hmac.Equal([]byte(tok), []byte(p.a.csrf(exp))) {
				http.Error(w, "formulário vencido, recarregue a página", http.StatusForbidden)
				return
			}
		}
		f(w, r, exp)
	}
}

func (p *painel) entrar(w http.ResponseWriter, r *http.Request) {
	ipr := ip(r)
	if p.a.bloqueado(ipr) {
		p.render(w, "entrar", "", map[string]any{"Erro": "Muitas tentativas. Tente de novo em 15 minutos."})
		return
	}
	if bcrypt.CompareHashAndPassword(p.hash, []byte(r.FormValue("senha"))) != nil {
		p.a.errou(ipr)
		p.render(w, "entrar", "", map[string]any{"Erro": "Senha incorreta."})
		return
	}
	p.a.novaSessao(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (p *painel) agendamentos(w http.ResponseWriter, r *http.Request, exp string) {
	ls, _ := p.n.S.ListarLembretes("", "ativo")
	ds, _ := p.n.S.ListarDestinatarios()
	nomes := map[string]string{}
	for _, d := range ds {
		nomes[d.ID] = d.Nome
	}
	p.render(w, "agendamentos", exp, map[string]any{"Lembretes": ls, "Nomes": nomes})
}

func (p *painel) historico(w http.ResponseWriter, r *http.Request, exp string) {
	proj, sit := r.URL.Query().Get("projeto"), r.URL.Query().Get("situacao")
	es, _ := p.n.S.ListarEnvios(proj, sit, 300)
	ps, _ := p.n.S.ListarProjetos()
	p.render(w, "historico", exp, map[string]any{"Envios": es, "Projetos": ps, "Projeto": proj, "Situacao": sit})
}

func (p *painel) destinatarios(w http.ResponseWriter, r *http.Request, exp string) {
	ds, _ := p.n.S.ListarDestinatarios()
	ps, _ := p.n.S.ListarProjetos()
	usos := map[string][]string{}
	for _, pr := range ps {
		for _, id := range pr.Destinatarios {
			usos[id] = append(usos[id], pr.Nome)
		}
	}
	p.render(w, "destinatarios", exp, map[string]any{"Destinatarios": ds, "Usos": usos, "Erro": r.URL.Query().Get("erro")})
}

func (p *painel) acaoDest(f func(id string, r *http.Request) error) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		dest := "/destinatarios"
		if err := f(r.PathValue("id"), r); err != nil {
			dest += "?erro=" + template.URLQueryEscaper(err.Error())
		}
		http.Redirect(w, r, dest, http.StatusSeeOther)
	}
}

func (p *painel) novoCodigo(w http.ResponseWriter, r *http.Request, exp string) {
	c, err := p.n.S.NovoCodigo(p.n.Agora())
	if err != nil {
		http.Error(w, "não deu para gerar o código", 500)
		return
	}
	usuario, _, _ := p.robo.Eu(r.Context())
	p.render(w, "codigo", exp, map[string]any{"Codigo": c, "Usuario": usuario})
}

func (p *painel) verCodigo(w http.ResponseWriter, r *http.Request, exp string) {
	c := r.PathValue("codigo")
	id, err := p.n.S.DestinatarioDoCodigo(c)
	dados := map[string]any{"Codigo": c, "SoStatus": true}
	if errors.Is(err, store.ErrNaoEncontrado) {
		dados["Vencido"] = true
	} else if id != "" {
		d, _ := p.n.S.Destinatario(id)
		dados["Chegou"] = d
	}
	p.render(w, "codigo", exp, dados)
}

func (p *painel) projetos(w http.ResponseWriter, r *http.Request, exp string) {
	ps, _ := p.n.S.ListarProjetos()
	ds, _ := p.n.S.ListarDestinatarios()
	p.render(w, "projetos", exp, map[string]any{"Projetos": ps, "Destinatarios": ds})
}

func (p *painel) gerarChave(w http.ResponseWriter, r *http.Request, exp string) {
	id := r.PathValue("id")
	chave, err := p.n.S.GerarChave(id)
	if err != nil {
		http.Error(w, "não deu para gerar a chave", 500)
		return
	}
	ps, _ := p.n.S.ListarProjetos()
	ds, _ := p.n.S.ListarDestinatarios()
	pr, _ := p.n.S.Projeto(id)
	p.render(w, "projetos", exp, map[string]any{"Projetos": ps, "Destinatarios": ds, "ChaveNova": chave, "ChaveProjeto": pr.Nome})
}

func (p *painel) ajustes(w http.ResponseWriter, r *http.Request, exp string) { p.ajustesCom(w, exp, "") }

func (p *painel) ajustesCom(w http.ResponseWriter, exp, erro string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	usuario, nome, err := p.robo.Eu(ctx)
	if err != nil && erro == "" {
		erro = "Não deu para falar com o Telegram agora."
	}
	p.render(w, "ajustes", exp, map[string]any{"Usuario": usuario, "Nome": nome, "Erro": erro})
}
```

- [ ] **Step 5: Templates**

`internal/painel/views/layout.html`:

```html
{{define "layout"}}<!doctype html>
<html lang="pt-BR" data-theme="corporate">
<head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>nudge</title>
<link rel="stylesheet" href="/static/app.css">
<script src="/static/htmx.min.js" defer></script>
</head>
<body class="min-h-screen bg-base-200" {{if .CSRF}}hx-headers='{"X-CSRF": "{{.CSRF}}"}'{{end}}>
{{if eq .Tela "entrar"}}{{template "conteudo" .}}{{else}}
<div class="drawer lg:drawer-open">
  <input id="menu" type="checkbox" class="drawer-toggle">
  <div class="drawer-content flex flex-col">
    <header class="navbar bg-base-100 border-b border-base-300 lg:hidden">
      <label for="menu" class="btn btn-ghost btn-sm" aria-label="Abrir menu">☰</label>
      <span class="font-semibold">nudge</span>
    </header>
    <main class="w-full p-6">{{template "conteudo" .}}</main>
  </div>
  <div class="drawer-side">
    <label for="menu" class="drawer-overlay" aria-label="Fechar menu"></label>
    <aside class="w-60 min-h-full bg-base-100 border-r border-base-300 flex flex-col">
      <div class="px-6 py-5 text-lg font-semibold">nudge</div>
      <ul class="menu w-full gap-1 px-3">
        <li><a href="/" class="{{if eq .Tela "agendamentos"}}menu-active{{end}}">Agendamentos</a></li>
        <li><a href="/historico" class="{{if eq .Tela "historico"}}menu-active{{end}}">Histórico</a></li>
        <li><a href="/destinatarios" class="{{if eq .Tela "destinatarios"}}menu-active{{end}}">Destinatários</a></li>
        <li><a href="/projetos" class="{{if eq .Tela "projetos"}}menu-active{{end}}">Projetos</a></li>
        <li><a href="/ajustes" class="{{if eq .Tela "ajustes"}}menu-active{{end}}">Ajustes</a></li>
      </ul>
      <form method="post" action="/sair" class="mt-auto p-3">
        <input type="hidden" name="csrf" value="{{.CSRF}}">
        <button class="btn btn-ghost btn-sm w-full justify-start">Sair</button>
      </form>
    </aside>
  </div>
</div>{{end}}
</body></html>{{end}}
```

`internal/painel/views/entrar.html`:

```html
{{define "conteudo"}}
<div class="min-h-screen flex items-center justify-center">
  <form method="post" action="/entrar" class="card bg-base-100 w-full max-w-sm shadow">
    <div class="card-body gap-4">
      <h1 class="card-title justify-center text-2xl">nudge</h1>
      {{if .Erro}}<div role="alert" class="alert alert-error">{{.Erro}}</div>{{end}}
      <label class="floating-label">
        <span>Senha</span>
        <input type="password" name="senha" placeholder="Senha" class="input input-lg w-full" required autofocus autocomplete="current-password">
      </label>
      <button class="btn btn-primary btn-lg">Entrar</button>
    </div>
  </form>
</div>
{{end}}
```

`internal/painel/views/agendamentos.html`:

```html
{{define "conteudo"}}
<h1 class="text-2xl font-semibold mb-6">Agendamentos</h1>
<div class="card bg-base-100 shadow-sm"><div class="overflow-x-auto">
<table class="table">
  <thead><tr><th>Projeto</th><th>Mensagem</th><th>Próximo envio</th><th>Recorrência</th><th>Para</th><th></th></tr></thead>
  <tbody>
  {{range .Lembretes}}
    <tr>
      <td><span class="badge badge-ghost">{{.ProjetoNome}}</span></td>
      <td class="max-w-md whitespace-pre-line">{{.Mensagem}}</td>
      <td>{{dataHora .Quando}}</td>
      <td>{{recorrencia .}}</td>
      <td>{{if .Para}}{{range $i, $id := .Para}}{{if $i}}, {{end}}{{index $.Nomes $id}}{{end}}{{else}}<span class="opacity-60">padrões do projeto</span>{{end}}</td>
      <td class="text-right">
        <button class="btn btn-ghost btn-sm text-error" onclick="document.getElementById('cancelar_{{.ID}}').showModal()">Cancelar</button>
        <dialog id="cancelar_{{.ID}}" class="modal">
          <form method="post" action="/lembretes/{{.ID}}/cancelar" class="modal-box text-left">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <h3 class="text-lg font-semibold">Cancelar lembrete?</h3>
            <p class="py-4">"{{.Mensagem}}" deixa de ser enviado.</p>
            <div class="modal-action">
              <button type="button" class="btn" onclick="this.closest('dialog').close()">Voltar</button>
              <button class="btn btn-error">Cancelar lembrete</button>
            </div>
          </form>
        </dialog>
      </td>
    </tr>
  {{else}}
    <tr><td colspan="6" class="text-center py-10 opacity-60">Nenhum lembrete ativo. Peça a um agente: "me lembre…".</td></tr>
  {{end}}
  </tbody>
</table>
</div></div>
{{end}}
```

`internal/painel/views/historico.html`:

```html
{{define "conteudo"}}
<h1 class="text-2xl font-semibold mb-6">Histórico</h1>
<form method="get" class="flex flex-wrap gap-3 mb-4">
  <select name="projeto" class="select select-sm w-48" onchange="this.form.submit()">
    <option value="">Todos os projetos</option>
    {{range .Projetos}}<option value="{{.Nome}}" {{if eq $.Projeto .Nome}}selected{{end}}>{{.Nome}}</option>{{end}}
  </select>
  <select name="situacao" class="select select-sm w-40" onchange="this.form.submit()">
    <option value="">Todas</option>
    <option value="enviado" {{if eq .Situacao "enviado"}}selected{{end}}>Enviados</option>
    <option value="pendente" {{if eq .Situacao "pendente"}}selected{{end}}>Tentando</option>
    <option value="falhou" {{if eq .Situacao "falhou"}}selected{{end}}>Falharam</option>
  </select>
</form>
<div class="card bg-base-100 shadow-sm"><div class="overflow-x-auto">
<table class="table">
  <thead><tr><th>Quando</th><th>Projeto</th><th>Para</th><th>Mensagem</th><th>Situação</th></tr></thead>
  <tbody>
  {{range .Envios}}
    <tr>
      <td class="whitespace-nowrap">{{dataHora .CriadoEm}}</td>
      <td><span class="badge badge-ghost">{{.ProjetoNome}}</span></td>
      <td>{{.DestinatarioNome}}</td>
      <td class="max-w-md whitespace-pre-line">{{.Mensagem}}</td>
      <td>
        {{if eq .Situacao "enviado"}}<span class="badge badge-success badge-soft">Enviado</span>
        {{else if eq .Situacao "falhou"}}<span class="badge badge-error badge-soft">Falhou</span><div class="text-xs opacity-70 mt-1">{{.Erro}}</div>
        {{else}}<span class="badge badge-warning badge-soft">Tentando ({{.Tentativas}}/3)</span>{{end}}
      </td>
    </tr>
  {{else}}
    <tr><td colspan="5" class="text-center py-10 opacity-60">Nada enviado ainda.</td></tr>
  {{end}}
  </tbody>
</table>
</div></div>
{{end}}
```

`internal/painel/views/destinatarios.html`:

```html
{{define "conteudo"}}
<div class="flex items-center justify-between mb-6">
  <h1 class="text-2xl font-semibold">Destinatários</h1>
  <button class="btn btn-primary" hx-post="/destinatarios/codigo" hx-target="#modal_codigo_corpo" onclick="modal_codigo.showModal()">Adicionar</button>
</div>
{{if .Erro}}<div role="alert" class="alert alert-error mb-4">{{.Erro}}</div>{{end}}
<dialog id="modal_codigo" class="modal" onclose="location.reload()">
  <div class="modal-box text-center" id="modal_codigo_corpo"><span class="loading loading-spinner"></span></div>
</dialog>
<div class="card bg-base-100 shadow-sm"><div class="overflow-x-auto">
<table class="table">
  <thead><tr><th>Nome</th><th>Tipo</th><th>Projetos</th><th>Situação</th><th></th></tr></thead>
  <tbody>
  {{range .Destinatarios}}
    <tr>
      <td class="font-medium">{{.Nome}}</td>
      <td>{{if eq .Tipo "grupo"}}Grupo{{else}}Pessoa{{end}}</td>
      <td>{{range $i, $n := index $.Usos .ID}}{{if $i}}, {{end}}{{$n}}{{else}}<span class="opacity-60">nenhum</span>{{end}}</td>
      <td>{{if .Pausado}}<span class="badge badge-warning badge-soft">Pausado</span>{{else}}<span class="badge badge-success badge-soft">Recebendo</span>{{end}}</td>
      <td class="text-right whitespace-nowrap">
        <form method="post" action="/destinatarios/{{.ID}}/testar" class="inline"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button class="btn btn-ghost btn-sm">Testar</button></form>
        <button class="btn btn-ghost btn-sm" onclick="document.getElementById('renomear_{{.ID}}').showModal()">Renomear</button>
        <form method="post" action="/destinatarios/{{.ID}}/pausar" class="inline"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="pausado" value="{{if .Pausado}}0{{else}}1{{end}}"><button class="btn btn-ghost btn-sm">{{if .Pausado}}Retomar{{else}}Pausar{{end}}</button></form>
        <button class="btn btn-ghost btn-sm text-error" onclick="document.getElementById('remover_{{.ID}}').showModal()">Remover</button>
        <dialog id="renomear_{{.ID}}" class="modal">
          <form method="post" action="/destinatarios/{{.ID}}/renomear" class="modal-box text-left">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <h3 class="text-lg font-semibold mb-4">Renomear</h3>
            <input name="nome" value="{{.Nome}}" class="input input-lg w-full" required>
            <div class="modal-action"><button type="button" class="btn" onclick="this.closest('dialog').close()">Voltar</button><button class="btn btn-primary">Salvar</button></div>
          </form>
        </dialog>
        <dialog id="remover_{{.ID}}" class="modal">
          <form method="post" action="/destinatarios/{{.ID}}/remover" class="modal-box text-left">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <h3 class="text-lg font-semibold">Remover {{.Nome}}?</h3>
            <p class="py-4">Ele para de receber avisos e sai dos projetos. O histórico dele também some.</p>
            <div class="modal-action"><button type="button" class="btn" onclick="this.closest('dialog').close()">Voltar</button><button class="btn btn-error">Remover</button></div>
          </form>
        </dialog>
      </td>
    </tr>
  {{else}}
    <tr><td colspan="5" class="text-center py-10 opacity-60">Ninguém cadastrado. Clique em Adicionar.</td></tr>
  {{end}}
  </tbody>
</table>
</div></div>
{{end}}
```

`internal/painel/views/codigo.html` (fragmento, sem layout):

```html
{{define "codigo"}}
{{if .SoStatus}}
  {{if .Chegou}}
    <div class="alert alert-success justify-center">Chegou: {{.Chegou.Nome}}</div>
    <form method="post" action="/destinatarios/{{.Chegou.ID}}/renomear" class="mt-4 flex flex-col gap-3">
      <input type="hidden" name="csrf" value="{{.CSRF}}">
      <input name="nome" value="{{.Chegou.Nome}}" class="input input-lg w-full text-center" required>
      <button class="btn btn-primary btn-lg">Salvar</button>
    </form>
  {{else if .Vencido}}
    <div class="alert alert-warning justify-center">Código vencido. Feche e gere outro.</div>
  {{else}}
    <div hx-get="/destinatarios/codigo/{{.Codigo}}" hx-trigger="every 2s" hx-target="#status_codigo" hx-swap="innerHTML">
      <span class="loading loading-dots"></span><p class="opacity-70">Esperando a mensagem…</p>
    </div>
  {{end}}
{{else}}
  <h3 class="text-xl font-semibold">Adicionar destinatário</h3>
  <p class="py-3 opacity-80">Mande esta mensagem para o robô, na conversa ou num grupo em que ele está. Vale 30 minutos.</p>
  <div class="flex items-center justify-center gap-2">
    <code id="msg_codigo" class="text-2xl font-mono bg-base-200 rounded px-4 py-3">/entrar@{{.Usuario}} {{.Codigo}}</code>
    <button class="btn btn-ghost" onclick="navigator.clipboard.writeText(msg_codigo.innerText); this.innerText='Copiado'">Copiar</button>
  </div>
  <div id="status_codigo" class="mt-6">
    <div hx-get="/destinatarios/codigo/{{.Codigo}}" hx-trigger="every 2s" hx-target="#status_codigo" hx-swap="innerHTML">
      <span class="loading loading-dots"></span><p class="opacity-70">Esperando a mensagem…</p>
    </div>
  </div>
  <div class="modal-action justify-center"><button class="btn" onclick="this.closest('dialog').close()">Fechar</button></div>
{{end}}
{{end}}
```

`internal/painel/views/projetos.html`:

```html
{{define "conteudo"}}
<h1 class="text-2xl font-semibold mb-6">Projetos</h1>
{{if .ChaveNova}}
<dialog id="modal_chave" class="modal modal-open">
  <div class="modal-box text-center">
    <h3 class="text-lg font-semibold">Chave do projeto {{.ChaveProjeto}}</h3>
    <p class="py-3 opacity-80">Copie agora: ela não aparece de novo. Use em <code>Authorization: Bearer …</code>.</p>
    <code id="chave_nova" class="block break-all font-mono bg-base-200 rounded p-3">{{.ChaveNova}}</code>
    <div class="modal-action justify-center">
      <button class="btn btn-ghost" onclick="navigator.clipboard.writeText(chave_nova.innerText); this.innerText='Copiado'">Copiar</button>
      <a href="/projetos" class="btn btn-primary">Pronto</a>
    </div>
  </div>
</dialog>
{{end}}
<div class="card bg-base-100 shadow-sm"><div class="overflow-x-auto">
<table class="table">
  <thead><tr><th>Projeto</th><th>Destinatários padrão</th><th>Último envio</th><th>Chave</th><th></th></tr></thead>
  <tbody>
  {{range $p := .Projetos}}
    <tr>
      <td class="font-medium">{{$p.Nome}}</td>
      <td>{{range $i, $d := $.Destinatarios}}{{if tem $p.Destinatarios $d.ID}}<span class="badge badge-ghost mr-1">{{$d.Nome}}</span>{{end}}{{end}}{{if not $p.Destinatarios}}<span class="opacity-60">nenhum</span>{{end}}</td>
      <td>{{dataHoraP $p.UltimoEnvioEm}}</td>
      <td>{{if $p.TemChave}}<span class="badge badge-success badge-soft">Gerada</span>{{else}}<span class="opacity-60">sem chave</span>{{end}}</td>
      <td class="text-right whitespace-nowrap">
        <button class="btn btn-ghost btn-sm" onclick="document.getElementById('dest_{{$p.ID}}').showModal()">Destinatários</button>
        <button class="btn btn-ghost btn-sm" onclick="document.getElementById('chave_{{$p.ID}}').showModal()">{{if $p.TemChave}}Trocar chave{{else}}Gerar chave{{end}}</button>
        <button class="btn btn-ghost btn-sm text-error" onclick="document.getElementById('rem_{{$p.ID}}').showModal()">Remover</button>
        <dialog id="dest_{{$p.ID}}" class="modal">
          <form method="post" action="/projetos/{{$p.ID}}/destinatarios" class="modal-box text-left">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <h3 class="text-lg font-semibold mb-4">Quem recebe os avisos de {{$p.Nome}}</h3>
            {{range $.Destinatarios}}
              <label class="flex items-center gap-3 py-2"><input type="checkbox" class="checkbox" name="destinatario" value="{{.ID}}" {{if tem $p.Destinatarios .ID}}checked{{end}}> {{.Nome}}</label>
            {{else}}<p class="opacity-70">Cadastre um destinatário primeiro.</p>{{end}}
            <div class="modal-action"><button type="button" class="btn" onclick="this.closest('dialog').close()">Voltar</button><button class="btn btn-primary">Salvar</button></div>
          </form>
        </dialog>
        <dialog id="chave_{{$p.ID}}" class="modal">
          <form method="post" action="/projetos/{{$p.ID}}/chave" class="modal-box text-left">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <h3 class="text-lg font-semibold">{{if $p.TemChave}}Trocar a chave de {{$p.Nome}}?{{else}}Gerar chave para {{$p.Nome}}?{{end}}</h3>
            <p class="py-4">{{if $p.TemChave}}A chave atual para de funcionar na hora.{{else}}A chave serve para o código do projeto mandar avisos pela API.{{end}}</p>
            <div class="modal-action"><button type="button" class="btn" onclick="this.closest('dialog').close()">Voltar</button><button class="btn btn-primary">{{if $p.TemChave}}Trocar{{else}}Gerar{{end}}</button></div>
          </form>
        </dialog>
        <dialog id="rem_{{$p.ID}}" class="modal">
          <form method="post" action="/projetos/{{$p.ID}}/remover" class="modal-box text-left">
            <input type="hidden" name="csrf" value="{{$.CSRF}}">
            <h3 class="text-lg font-semibold">Remover {{$p.Nome}}?</h3>
            <p class="py-4">Os lembretes e o histórico do projeto somem, e a chave para de funcionar.</p>
            <div class="modal-action"><button type="button" class="btn" onclick="this.closest('dialog').close()">Voltar</button><button class="btn btn-error">Remover</button></div>
          </form>
        </dialog>
      </td>
    </tr>
  {{else}}
    <tr><td colspan="5" class="text-center py-10 opacity-60">Nenhum projeto ainda. Eles aparecem no primeiro aviso ou lembrete.</td></tr>
  {{end}}
  </tbody>
</table>
</div></div>
{{end}}
```

`internal/painel/views/ajustes.html`:

```html
{{define "conteudo"}}
<h1 class="text-2xl font-semibold mb-6">Ajustes</h1>
{{if .Erro}}<div role="alert" class="alert alert-error mb-4">{{.Erro}}</div>{{end}}
<form method="post" action="/ajustes/nome" class="card bg-base-100 shadow-sm">
  <div class="card-body gap-4">
    <input type="hidden" name="csrf" value="{{.CSRF}}">
    <h2 class="card-title">Robô do Telegram</h2>
    <label class="floating-label">
      <span>Nome do robô</span>
      <input name="nome" value="{{.Nome}}" placeholder="Nome do robô" class="input input-lg w-full max-w-md" required maxlength="64">
    </label>
    <p class="opacity-70">Usuário: @{{.Usuario}} (o Telegram não deixa trocar).</p>
    <div><button class="btn btn-primary">Salvar nome</button></div>
  </div>
</form>
{{end}}
```

- [ ] **Step 6: Rodar os testes**

Run: `make css && go test ./internal/painel/ -v`
Expected: PASS. Se algum template falhar com "can't evaluate field", confira o nome do campo em `painel.go` (`Lembretes`, `Envios`, `Destinatarios`, `Projetos`, `Usos`, `Nomes`).

- [ ] **Step 7: Commit**

```bash
git add internal/painel web Makefile go.mod go.sum
git commit -m "feat(painel): login, agendamentos, histórico, destinatários, projetos e ajustes"
```

---

### Task 8: Juntar tudo no `main.go`, Docker e compose

**Files:**
- Rewrite: `cmd/nudge/main.go`, `Dockerfile`, `docker-compose.yml`
- Test: manual com `make run` e o navegador

**Interfaces:**
- Consumes: todos os pacotes anteriores.

- [ ] **Step 1: `cmd/nudge/main.go` final**

```go
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/leomaciel/nudge/internal/api"
	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/config"
	"github.com/leomaciel/nudge/internal/entrada"
	"github.com/leomaciel/nudge/internal/mcp"
	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/painel"
	"github.com/leomaciel/nudge/internal/store"
	"github.com/leomaciel/nudge/internal/telegram"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-senha" {
		fmt.Fprint(os.Stderr, "Senha: ")
		senha, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		h, err := bcrypt.GenerateFromPassword([]byte(strings.TrimSpace(senha)), bcrypt.DefaultCost)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(h))
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	s, err := store.Abrir(cfg.Banco)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	tg := telegram.Novo(cfg.BotToken)
	n := &nucleo.Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": tg}, Agora: func() time.Time { return time.Now().In(store.Fuso) }}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				n.Tick()
			}
		}
	}()
	go entrada.Rodar(ctx, tg, s, n.Agora)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.Handle("/mcp", mcp.Handler(n, cfg.MCPToken))
	mux.Handle("/api/", api.Handler(n))
	mux.Handle("/", painel.Novo(n, tg, cfg.SenhaHash, cfg.SessaoSegredo))

	srv := &http.Server{Addr: ":" + cfg.Porta, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("nudge ouvindo em :%s (%s)", cfg.Porta, cfg.URL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(sh)
}
```

Nota: o cookie é `Secure`; rodando local em `http://localhost` o Chrome aceita cookie `Secure` em localhost.

- [ ] **Step 2: Testar local de ponta a ponta**

```bash
cp .env.example .env
go run ./cmd/nudge hash-senha   # digite uma senha de teste; cole o hash em PAINEL_SENHA_HASH (entre aspas simples)
openssl rand -hex 32            # cole em MCP_TOKEN
openssl rand -hex 32            # cole em SESSAO_SEGREDO
# TELEGRAM_BOT_TOKEN: o token do robô iAgent (o mesmo do ALERT_TELEGRAM_TOKEN do prospect na VPS)
make run
```

Abra `http://localhost:8080`, entre, vá em Destinatários › Adicionar, mande a mensagem ao robô e confira "Chegou". Em Projetos não há nada ainda. Depois:

```bash
curl -s -X POST localhost:8080/mcp -H "Authorization: Bearer $MCP_TOKEN" -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"avisar","arguments":{"projeto":"teste","mensagem":"oi <b>&</b>","para":["<nome cadastrado>"]}}}'
```

Expected: chega no Telegram "**teste** / oi <b>&</b>" (os sinais aparecem literais) e o envio aparece no Histórico; o projeto `teste` aparece em Projetos.

Antes de rodar, confira que nenhum outro serviço lê o robô: `curl -s https://api.telegram.org/bot$TELEGRAM_BOT_TOKEN/getWebhookInfo` deve ter `"url":""`. Se tiver webhook, pare e avise o Leo (o nudge e o webhook brigariam pelas mensagens).

- [ ] **Step 3: `Dockerfile`**

```dockerfile
FROM debian:bookworm-slim AS css
ARG TAILWIND=v4.3.5
ARG DAISY=v5.8.3
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /src
RUN mkdir .bin \
 && curl -sSfL -o .bin/tailwindcss https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND}/tailwindcss-linux-x64 \
 && chmod +x .bin/tailwindcss \
 && curl -sSfL -o .bin/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/${DAISY}/daisyui.mjs
COPY web web
COPY internal/painel/views internal/painel/views
RUN .bin/tailwindcss -i web/input.css -o app.css --minify

FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=css /src/app.css internal/painel/static/app.css
RUN CGO_ENABLED=0 go build -ldflags="-w -s" -o /nudge ./cmd/nudge

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /nudge /nudge
EXPOSE 8080
ENTRYPOINT ["/nudge"]
```

- [ ] **Step 4: `docker-compose.yml`**

```yaml
services:
  nudge:
    image: ghcr.io/leo-cmp/nudge:latest
    container_name: nudge
    restart: unless-stopped
    env_file: .env
    environment:
      DATABASE_URL: /data/nudge.db
    volumes:
      - nudge-data:/data
    networks:
      - traefik-public
    labels:
      - traefik.enable=true
      - traefik.http.routers.nudge.rule=Host(`${NUDGE_HOST}`)
      - traefik.http.routers.nudge.entrypoints=websecure
      - traefik.http.routers.nudge.tls=true
      - traefik.http.routers.nudge.tls.certresolver=myresolver
      - traefik.http.services.nudge.loadbalancer.server.port=8080
      - traefik.docker.network=traefik-public

volumes:
  nudge-data:

networks:
  traefik-public:
    external: true
```

Acrescente `NUDGE_HOST=nudge.exemplo.com.br` ao `.env.example` (o host sem `https://`, usado só pelo compose).

- [ ] **Step 5: Build da imagem**

Run: `docker build -t nudge-local . && docker run --rm -e NUDGE_URL=x nudge-local; echo rc=$?`
Expected: build ok; o container sai com "faltam variáveis: …" (prova que o binário roda e valida o ambiente).

- [ ] **Step 6: `.dockerignore`, tidy e commit**

`.dockerignore`:

```
.bin
.env
data
.worktrees
.git
```

```bash
go mod tidy && go vet ./... && go test ./...
git add -A
git commit -m "feat: main com agendador, robô, MCP, API e painel; Docker e compose"
```

---

### Task 9: Documentação, publicação e limpeza

**Files:**
- Rewrite: `README.md`
- Create: `/home/leo/Obsidian/iBrain/wiki/ferramentas/nudge.md` (fora do repo)
- Modify: `/home/leo/.claude/CLAUDE.md` (fora do repo)

- [ ] **Step 1: `README.md`**

```markdown
# Nudge

Avisos e lembretes no Telegram para os projetos do Leo. Um servidor só, com painel.

- **Painel:** `NUDGE_URL` (senha única). Agendamentos, histórico, destinatários, projetos e nome do robô.
- **Agente (MCP):** `claude mcp add --scope user --transport http nudge $NUDGE_URL/mcp --header "Authorization: Bearer $MCP_TOKEN"`. Ferramentas: `avisar`, `lembrar`, `listar`, `cancelar`, `destinatarios`.
- **Código:** `POST $NUDGE_URL/api/avisar` e `/api/lembrar` com `Authorization: Bearer nk_…` (chave gerada em Projetos).

    curl -X POST $NUDGE_URL/api/avisar -H "Authorization: Bearer nk_…" \
      -H "Content-Type: application/json" -d '{"mensagem":"Nova referência iniciada"}'

    curl -X POST $NUDGE_URL/api/lembrar -H "Authorization: Bearer nk_…" \
      -H "Content-Type: application/json" -d '{"mensagem":"Rodar a coleta","cron":"0 9 L * *"}'

Campos: `mensagem` (obrigatório), `para` (nomes; vazio = padrões do projeto), e no `lembrar` exatamente um entre `quando` (ISO-8601, sem fuso = São Paulo) e `cron` (5 campos, fuso São Paulo, `L` no dia do mês = último dia).

## Destinatários

Em Destinatários › Adicionar o painel mostra `/entrar@robo CÓDIGO`. Mande na conversa com o robô ou num grupo em que ele está (vale 30 min).

## Rodar

    cp .env.example .env   # preencha (hash da senha: go run ./cmd/nudge hash-senha)
    make run               # http://localhost:8080
    make test

Deploy: push no `main` publica `ghcr.io/leo-cmp/nudge:latest`; na VPS, `cd /opt/nudge && docker compose pull && docker compose up -d`.
```

- [ ] **Step 2: Página no iBrain**

Confira primeiro onde ficam páginas de ferramenta: `ls /home/leo/Obsidian/iBrain/wiki/`. Se existir uma pasta de ferramentas/serviços, use-a; senão crie `wiki/ferramentas/`. Conteúdo de `nudge.md`:

```markdown
# nudge — avisos e lembretes no Telegram

- Painel: <NUDGE_URL> (senha no gerenciador de senhas do Leo).
- Repo: github.com/leo-cmp/nudge · roda na VPS 212.85.17.253 em /opt/nudge.

## Pelo agente
Já registrado no Claude Code (escopo usuário). Basta pedir:
- "use o nudge para me avisar quando X" → ferramenta `avisar`.
- "me lembre todo último dia do mês às 9h de Y" → `lembrar` com `cron: "0 9 L * *"`.
- `projeto` = nome da pasta do repo. `para` = nomes da ferramenta `destinatarios` (vazio = padrões do projeto, escolhidos no painel).

## Pelo código
Gere a chave em Projetos e guarde no .env do projeto (ex.: `NUDGE_KEY`).
`POST <NUDGE_URL>/api/avisar` {"mensagem": "…"} · `POST /api/lembrar` {"mensagem","quando"|"cron"} · header `Authorization: Bearer nk_…`.

## Cron (fuso São Paulo)
`0 9 * * *` todo dia 9h · `0 9 1 * *` dia 1 · `0 9 L * *` último dia do mês · `0 18 * * 5` toda sexta 18h.
```

- [ ] **Step 3: Linha no CLAUDE.md global**

Acrescente ao fim de `/home/leo/.claude/CLAUDE.md`:

```
- Avisos e lembretes no Telegram (de qualquer projeto): use o nudge (MCP `nudge`, ou a API com a chave do projeto). Guia: `/home/leo/Obsidian/iBrain/wiki/ferramentas/nudge.md`.
```

(Ajuste o caminho se o Step 2 usou outra pasta.)

- [ ] **Step 4: Apagar os `nudge.db` espalhados**

Liste antes e só apague o que for `nudge.db`, `nudge.db-shm` e `nudge.db-wal`:

```bash
find /home/leo -maxdepth 4 \( -name nudge.db -o -name nudge.db-shm -o -name nudge.db-wal \) -not -path '*/node_modules/*' -print
find /home/leo -maxdepth 4 \( -name nudge.db -o -name nudge.db-shm -o -name nudge.db-wal \) -not -path '*/node_modules/*' -delete
```

- [ ] **Step 5: Marcar o pacote do npm como abandonado**

```bash
npm deprecate @leo-cmp/nudge-mcp "O nudge agora é um servidor: https://github.com/leo-cmp/nudge"
```

Se o `npm` pedir login, pare e peça ao Leo para rodar esse comando (é a conta dele).

- [ ] **Step 6: Commit, PR e merge**

```bash
git add README.md
git commit -m "docs: README do nudge servidor"
git push -u origin painel
gh pr create --title "Nudge: servidor único com painel" --body "Implementa docs/specs/2026-12-23-nudge-servidor-e-painel-design.md."
```

O merge no `main` publica a imagem `ghcr.io/leo-cmp/nudge:latest` (workflow `deploy.yml`).

---

### Task 10: Subir na VPS e registrar o MCP

Só depois do merge e com o domínio criado pelo Leo (`NUDGE_HOST`).

- [ ] **Step 1: Conferir o DNS**

Run: `getent hosts <NUDGE_HOST>`
Expected: aponta para a VPS (ou para a Cloudflare, se o Leo usar o proxy dela).

- [ ] **Step 2: Montar `/opt/nudge` na VPS**

```bash
ssh root@212.85.17.253 'mkdir -p /opt/nudge'
scp docker-compose.yml root@212.85.17.253:/opt/nudge/
```

Crie `/opt/nudge/.env` na VPS com: `NUDGE_URL=https://<NUDGE_HOST>`, `NUDGE_HOST=<NUDGE_HOST>`, `TELEGRAM_BOT_TOKEN` (o mesmo `ALERT_TELEGRAM_TOKEN` do prospect na VPS), `PAINEL_SENHA_HASH` (o Leo gera com `docker run --rm -i ghcr.io/leo-cmp/nudge hash-senha` e cola), `MCP_TOKEN` e `SESSAO_SEGREDO` (`openssl rand -hex 32` cada). O hash bcrypt vai literal no `.env` (o `env_file` do compose não interpreta `$`). Permissão: `chmod 600 /opt/nudge/.env`.

- [ ] **Step 3: Subir**

```bash
ssh root@212.85.17.253 'cd /opt/nudge && docker compose pull && docker compose up -d && sleep 3 && docker logs --tail 20 nudge'
curl -s https://<NUDGE_HOST>/health
```

Expected: `ok`.

- [ ] **Step 4: Registrar o MCP no Claude Code**

```bash
claude mcp add --scope user --transport http nudge https://<NUDGE_HOST>/mcp --header "Authorization: Bearer <MCP_TOKEN>"
```

Abra uma sessão nova e confira que as ferramentas do `nudge` aparecem.

- [ ] **Step 5: Conferir o "Pronto quando" da spec**

1. Painel abre só com a senha.
2. Leo cadastra a si mesmo e um grupo pela palavra-chave.
3. Numa sessão do fipe: "me lembre todo último dia do mês às 9h de colocar a coleta para rodar localmente" → aparece em Agendamentos como "todo último dia do mês às 9h".
4. Gerar a chave do projeto fipe e rodar o `curl` de `/api/avisar` → chega "**fipe** / …" e aparece no Histórico.
5. Trocar o nome do robô em Ajustes → aparece no Telegram.
6. Página do iBrain e linha do CLAUDE.md existem; `find /home/leo -name nudge.db` não acha nada.
