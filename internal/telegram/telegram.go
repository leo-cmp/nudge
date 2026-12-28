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
