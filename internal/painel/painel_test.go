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

func (r *robo) Eu(context.Context) (string, string, error)    { return "NudgeBot", r.nome, nil }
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

// telas com dados exercitam os blocos range dos templates.
func TestTelasComDados(t *testing.T) {
	h, s := montar(t)
	cookie := entrar(h, "senha-certa", "5.5.5.5").Result().Cookies()[0]
	d, _ := s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", time.Now())
	p, _ := s.ProjetoPorNome("fipe", time.Now())
	s.DefinirDestinatariosPadrao(p.ID, []string{d.ID})
	s.CriarLembrete(store.Lembrete{ProjetoID: p.ID, Mensagem: "beber água", Tipo: "unico", Quando: time.Now().Add(time.Hour), Situacao: "ativo"})
	s.CriarEnvio(store.Envio{ProjetoID: p.ID, DestinatarioID: d.ID, Canal: "telegram", Endereco: "1", Mensagem: "oi", Situacao: "pendente", ProximaEm: time.Now(), CriadoEm: time.Now()})
	exp := cookie.Value[:strings.Index(cookie.Value, ".")]
	csrf := (&auth{segredo: []byte(strings.Repeat("s", 32))}).csrf(exp)
	for _, c := range []struct{ m, p, achar string }{
		{"GET", "/", "beber água"}, {"GET", "/historico", "oi"}, {"GET", "/projetos", "fipe"},
		{"POST", "/destinatarios/codigo", "/entrar@NudgeBot"}, {"POST", "/projetos/" + p.ID + "/chave", "Chave do projeto fipe"},
	} {
		r := httptest.NewRequest(c.m, c.p, nil)
		r.Header.Set("X-CSRF", csrf)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), c.achar) {
			t.Errorf("%s %s: %d %s", c.m, c.p, w.Code, w.Body.String())
		}
	}
}
