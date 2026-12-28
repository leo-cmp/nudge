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
