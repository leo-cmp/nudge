package api

import (
	"encoding/json"
	"errors"
	"log"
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
	log.Printf("api: %v", err)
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
		qtd, _, err := n.Avisar(p, ped.Mensagem, ped.Para)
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
