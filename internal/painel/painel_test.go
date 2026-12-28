package painel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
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

func TestBloqueioComRequisicoesParalelas(t *testing.T) {
	h, _ := montar(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	incorretas := 0
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if strings.Contains(entrar(h, "errada", "9.9.9.9").Body.String(), "Senha incorreta") {
				mu.Lock()
				incorretas++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if incorretas != 5 {
		t.Fatal("só 5 tentativas deveriam chegar ao bcrypt:", incorretas)
	}
	if w := entrar(h, "senha-certa", "9.9.9.9"); !strings.Contains(w.Body.String(), "Muitas tentativas") {
		t.Fatal("senha certa deveria ser recusada enquanto bloqueado")
	}
}

func TestSenhaCertaZeraFalhas(t *testing.T) {
	h, _ := montar(t)
	for i := 0; i < 4; i++ {
		entrar(h, "errada", "8.8.8.8")
	}
	if w := entrar(h, "senha-certa", "8.8.8.8"); w.Code != 303 {
		t.Fatal(w.Code)
	}
	for i := 0; i < 4; i++ {
		entrar(h, "errada", "8.8.8.8")
	}
	if w := entrar(h, "senha-certa", "8.8.8.8"); w.Code != 303 {
		t.Fatal("contagem deveria ter zerado", w.Code)
	}
}

func TestBloqueioDura15MinDaQuintaFalha(t *testing.T) {
	a := &auth{erros: map[string][]time.Time{}}
	velho := time.Now().Add(-14 * time.Minute)
	a.erros["x"] = []time.Time{velho.Add(-time.Minute), velho, velho, velho, velho}
	if a.tentar("x") {
		t.Fatal("5ª falha há 14 min ainda bloqueia")
	}
	a.erros["x"][4] = time.Now().Add(-16 * time.Minute)
	if !a.tentar("x") {
		t.Fatal("depois de 15 min libera")
	}
}

func TestCodigoVencidoNoStatus(t *testing.T) {
	h, s := montar(t)
	cookie := entrar(h, "senha-certa", "6.6.6.6").Result().Cookies()[0]
	c, _ := s.NovoCodigo(time.Now().Add(-time.Hour)) // venceu há 30 min
	r := httptest.NewRequest("GET", "/destinatarios/codigo/"+c, nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Código vencido. Gere outro.") {
		t.Fatal(w.Code, w.Body.String())
	}
	c2, _ := s.NovoCodigo(time.Now())
	r = httptest.NewRequest("GET", "/destinatarios/codigo/"+c2, nil)
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "Esperando") {
		t.Fatal(w.Body.String())
	}
}
