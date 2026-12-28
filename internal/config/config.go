package config

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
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
	if _, err := bcrypt.Cost([]byte(c.SenhaHash)); err != nil {
		return nil, fmt.Errorf("PAINEL_SENHA_HASH inválido (use aspas simples no .env)")
	}
	return c, nil
}

func env(chave, padrao string) string {
	if v := strings.TrimSpace(os.Getenv(chave)); v != "" {
		return v
	}
	return padrao
}
