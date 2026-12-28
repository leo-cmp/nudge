package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnviarUsaHTMLENaoVazaToken(t *testing.T) {
	var corpo map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/botSEGREDO/sendMessage") {
			t.Errorf("caminho %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&corpo)
		w.WriteHeader(429)
		w.Write([]byte(`{"ok":false,"description":"Too Many Requests"}`))
	}))
	defer srv.Close()
	c := Novo("SEGREDO")
	c.Base = srv.URL
	err := c.Enviar(context.Background(), "42", "<b>x</b>")
	if err == nil || strings.Contains(err.Error(), "SEGREDO") || !strings.Contains(err.Error(), "429") {
		t.Fatalf("erro: %v", err)
	}
	if corpo["parse_mode"] != "HTML" || corpo["chat_id"] != "42" {
		t.Fatalf("corpo: %v", corpo)
	}
}
