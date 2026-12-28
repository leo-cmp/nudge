package mcp

import (
	"context"
	"encoding/json"
	"net/http"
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

const tok = "t0123456789012345678901234567890123"

func chamar(t *testing.T, h http.Handler, auth, corpo string) (int, map[string]any) {
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(corpo))
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestMCP(t *testing.T) {
	s, _ := store.Abrir(filepath.Join(t.TempDir(), "n.db"))
	defer s.Close()
	agora := time.Date(2027, 1, 10, 12, 0, 0, 0, store.Fuso)
	n := &nucleo.Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": nada{}}, Agora: func() time.Time { return agora }}
	d, _ := s.SalvarDestinatarioDoChat("telegram", "1", "pessoa", "Leo", agora)
	h := Handler(n, tok)

	if code, _ := chamar(t, h, "errado", `{}`); code != 401 {
		t.Fatal("sem token certo deveria dar 401")
	}
	_, out := chamar(t, h, tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if out["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatal(out)
	}
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if len(out["result"].(map[string]any)["tools"].([]any)) != 5 {
		t.Fatal(out)
	}
	// projeto novo criado pelo MCP, com para pelo nome
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"lembrar","arguments":{"projeto":"fipe","mensagem":"rodar coleta","cron":"0 9 L * *","para":["Leo"]}}}`)
	res := out["result"].(map[string]any)
	if res["isError"] == true || !strings.Contains(res["content"].([]any)[0].(map[string]any)["text"].(string), "todo último dia do mês às 9h") {
		t.Fatal(out)
	}
	if _, err := s.ProjetoPorNome("fipe", agora); err != nil {
		t.Fatal(err)
	}
	// nome desconhecido vira isError com a lista
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"avisar","arguments":{"projeto":"fipe","mensagem":"x","para":["Fulano"]}}}`)
	r4 := out["result"].(map[string]any)
	if r4["isError"] != true || !strings.Contains(r4["content"].([]any)[0].(map[string]any)["text"].(string), "Leo") {
		t.Fatal(out)
	}
	// tipo errado em para: erro, sem envio
	_, out = chamar(t, h, tok, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"avisar","arguments":{"projeto":"fipe","mensagem":"x","para":"Leo"}}}`)
	r5 := out["result"].(map[string]any)
	if r5["isError"] != true || !strings.Contains(r5["content"].([]any)[0].(map[string]any)["text"].(string), "argumentos inválidos") {
		t.Fatal(out)
	}
	if es, _ := s.ListarEnvios("", "", 10); len(es) != 0 {
		t.Fatal("não deveria criar envio", es)
	}
	// notificação não tem resposta
	if code, _ := chamar(t, h, tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Fatal(code)
	}
	_ = d
}
