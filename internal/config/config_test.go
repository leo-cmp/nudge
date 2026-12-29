package config

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func definir(t *testing.T, hash string) {
	t.Setenv("NUDGE_URL", "https://n.exemplo.com.br")
	t.Setenv("TELEGRAM_BOT_TOKEN", "123:abc")
	t.Setenv("PAINEL_SENHA_HASH", hash)
	t.Setenv("MCP_TOKEN", strings.Repeat("m", 32))
	t.Setenv("SESSAO_SEGREDO", strings.Repeat("s", 32))
}

func TestHashInvalidoFalha(t *testing.T) {
	definir(t, ".a.Zxyz") // o que sobra do hash depois do shell interpolar os $
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PAINEL_SENHA_HASH inválido (use aspas simples no .env)") {
		t.Fatal(err)
	}
}

func TestHashValidoPassa(t *testing.T) {
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	definir(t, string(h))
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}
