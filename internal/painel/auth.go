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

// tentar reserva uma tentativa antes do bcrypt; false = IP bloqueado.
// O bloqueio dura 15 min a partir da 5ª falha.
func (a *auth) tentar(ipr string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	agora := time.Now()
	e := a.erros[ipr]
	if n := len(e); n >= 5 {
		if agora.Sub(e[n-1]) < 15*time.Minute {
			return false
		}
		e = nil
	}
	a.erros[ipr] = append(e, agora)
	return true
}

// acertou apaga as falhas do IP (senha certa zera a contagem).
func (a *auth) acertou(ipr string) {
	a.mu.Lock()
	delete(a.erros, ipr)
	a.mu.Unlock()
}
