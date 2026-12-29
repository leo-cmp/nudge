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

	g := func(padrao string, f func(http.ResponseWriter, *http.Request, string)) {
		mux.HandleFunc(padrao, p.logado(f))
	}
	g("POST /sair", func(w http.ResponseWriter, r *http.Request, _ string) {
		http.SetCookie(w, &http.Cookie{Name: cookieSessao, Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
	})
	g("GET /{$}", p.agendamentos)
	g("POST /lembretes/{id}/cancelar", func(w http.ResponseWriter, r *http.Request, _ string) {
		if err := p.n.Cancelar(r.PathValue("id")); err != nil {
			log.Printf("painel: cancelar lembrete: %v", err)
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	g("GET /historico", p.historico)
	g("GET /destinatarios", p.destinatarios)
	g("POST /destinatarios/codigo", p.novoCodigo)
	g("GET /destinatarios/codigo/{codigo}", p.verCodigo)
	g("POST /destinatarios/{id}/renomear", p.acaoDest(func(id string, r *http.Request) error { return p.n.S.RenomearDestinatario(id, r.FormValue("nome")) }))
	g("POST /destinatarios/{id}/pausar", p.acaoDest(func(id string, r *http.Request) error {
		return p.n.S.PausarDestinatario(id, r.FormValue("pausado") == "1")
	}))
	g("POST /destinatarios/{id}/remover", p.acaoDest(func(id string, _ *http.Request) error { return p.n.S.RemoverDestinatario(id) }))
	g("POST /destinatarios/{id}/testar", p.acaoDest(func(id string, _ *http.Request) error { return p.n.Testar(id) }))
	g("GET /projetos", p.projetos)
	g("POST /projetos/{id}/destinatarios", func(w http.ResponseWriter, r *http.Request, _ string) {
		r.ParseForm()
		if err := p.n.S.DefinirDestinatariosPadrao(r.PathValue("id"), r.Form["destinatario"]); err != nil {
			log.Printf("painel: definir destinatários padrão: %v", err)
		}
		http.Redirect(w, r, "/projetos", http.StatusSeeOther)
	})
	g("POST /projetos/{id}/chave", p.gerarChave)
	g("POST /projetos/{id}/remover", func(w http.ResponseWriter, r *http.Request, _ string) {
		if err := p.n.S.RemoverProjeto(r.PathValue("id")); err != nil {
			log.Printf("painel: remover projeto: %v", err)
		}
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
	if !p.a.tentar(ipr) {
		p.render(w, "entrar", "", map[string]any{"Erro": "Muitas tentativas. Tente de novo em 15 minutos."})
		return
	}
	if bcrypt.CompareHashAndPassword(p.hash, []byte(r.FormValue("senha"))) != nil {
		p.render(w, "entrar", "", map[string]any{"Erro": "Senha incorreta."})
		return
	}
	p.a.acertou(ipr)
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
	id, err := p.n.S.DestinatarioDoCodigo(c, p.n.Agora())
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

func (p *painel) ajustes(w http.ResponseWriter, r *http.Request, exp string) {
	p.ajustesCom(w, exp, "")
}

func (p *painel) ajustesCom(w http.ResponseWriter, exp, erro string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	usuario, nome, err := p.robo.Eu(ctx)
	if err != nil && erro == "" {
		erro = "Não deu para falar com o Telegram agora."
	}
	p.render(w, "ajustes", exp, map[string]any{"Usuario": usuario, "Nome": nome, "Erro": erro})
}
