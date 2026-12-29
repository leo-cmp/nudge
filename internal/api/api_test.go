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
