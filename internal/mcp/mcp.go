package mcp

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/leomaciel/nudge/internal/agenda"
	"github.com/leomaciel/nudge/internal/api"
	"github.com/leomaciel/nudge/internal/nucleo"
)

type rpc struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func prop(tipo, desc string) map[string]any { return map[string]any{"type": tipo, "description": desc} }

var para = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Nomes dos destinatários (ferramenta destinatarios). Vazio = padrões do projeto."}
var projeto = prop("string", "Nome da pasta/repo do projeto, em minúsculas (ex.: fipe).")

var ferramentas = []map[string]any{
	{"name": "avisar", "description": "Manda agora uma mensagem no Telegram.", "inputSchema": map[string]any{"type": "object", "required": []string{"projeto", "mensagem"},
		"properties": map[string]any{"projeto": projeto, "mensagem": prop("string", "Texto do aviso."), "para": para}}},
	{"name": "lembrar", "description": "Agenda um lembrete: único (quando) ou recorrente (cron, 5 campos, fuso America/Sao_Paulo; L no dia do mês = último dia). Informe exatamente um dos dois. Se o usuário não disse a hora, pergunte antes.", "inputSchema": map[string]any{"type": "object", "required": []string{"projeto", "mensagem"},
		"properties": map[string]any{"projeto": projeto, "mensagem": prop("string", "Texto do lembrete."), "quando": prop("string", "ISO-8601; sem fuso vale São Paulo. Ex.: 2027-01-31T09:00:00"), "cron": prop("string", "Ex.: '0 9 L * *' = todo último dia do mês às 9h"), "para": para}}},
	{"name": "listar", "description": "Lista lembretes com o próximo envio.", "inputSchema": map[string]any{"type": "object",
		"properties": map[string]any{"projeto": prop("string", "Filtra por projeto."), "situacao": map[string]any{"type": "string", "enum": []string{"ativo", "concluido", "cancelado", "todos"}}}}},
	{"name": "cancelar", "description": "Cancela um lembrete ativo pelo id.", "inputSchema": map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{"id": prop("string", "Id do lembrete.")}}},
	{"name": "destinatarios", "description": "Lista os nomes dos destinatários cadastrados.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
}

type args struct {
	Projeto, Mensagem, Quando, Cron, Situacao, ID string
	Para                                          []string
}

func executar(n *nucleo.Nucleo, nome string, a args) (string, error) {
	switch nome {
	case "avisar", "lembrar":
		p, err := n.Projeto(a.Projeto)
		if err != nil {
			return "", err
		}
		if nome == "avisar" {
			criados, enviados, err := n.Avisar(p, a.Mensagem, a.Para)
			if err != nil {
				return "", err
			}
			texto := fmt.Sprintf("Aviso enviado para %d destinatário(s)", enviados)
			if enviados < criados {
				texto += fmt.Sprintf("; %d na fila de nova tentativa", criados-enviados)
			}
			return texto + ".", nil
		}
		l, err := n.Lembrar(p, a.Mensagem, a.Quando, a.Cron, a.Para)
		if err != nil {
			return "", err
		}
		quando := l.Quando.Format("02/01/2006 15:04")
		if l.Cron != "" {
			return fmt.Sprintf("Lembrete %s criado: %s. Próximo envio: %s.", l.ID, agenda.Descrever(l.Cron), quando), nil
		}
		return fmt.Sprintf("Lembrete %s criado para %s.", l.ID, quando), nil
	case "listar":
		ls, err := n.S.ListarLembretes(strings.ToLower(a.Projeto), a.Situacao)
		if err != nil || len(ls) == 0 {
			return "Nenhum lembrete.", err
		}
		var b strings.Builder
		for _, l := range ls {
			rec := "único"
			if l.Cron != "" {
				rec = agenda.Descrever(l.Cron)
			}
			fmt.Fprintf(&b, "- %s [%s] %s — %s, próximo %s (%s)\n", l.ID, l.ProjetoNome, l.Mensagem, rec, l.Quando.Format("02/01/2006 15:04"), l.Situacao)
		}
		return b.String(), nil
	case "cancelar":
		return "Lembrete cancelado.", n.Cancelar(a.ID)
	case "destinatarios":
		ds, err := n.S.ListarDestinatarios()
		if err != nil || len(ds) == 0 {
			return "Nenhum destinatário. Cadastre no painel.", err
		}
		nomes := make([]string, len(ds))
		for i, d := range ds {
			nomes[i] = d.Nome
		}
		return strings.Join(nomes, "\n"), nil
	}
	return "", &nucleo.ErroUsuario{Msg: "ferramenta desconhecida: " + nome}
}

func Handler(n *nucleo.Nucleo, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" || subtle.ConstantTimeCompare([]byte(api.Bearer(r)), []byte(token)) != 1 { // token vazio nunca autentica
			http.Error(w, "não autorizado", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "só POST", http.StatusMethodNotAllowed)
			return
		}
		var req rpc
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "JSON inválido", http.StatusBadRequest)
			return
		}
		if len(req.ID) == 0 { // notificação
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		var rpcErr map[string]any
		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			json.Unmarshal(req.Params, &p)
			if p.ProtocolVersion == "" {
				p.ProtocolVersion = "2025-06-18"
			}
			result = map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "nudge", "version": "2.0.0"}}
		case "ping":
			result = map[string]any{}
		case "tools/list":
			result = map[string]any{"tools": ferramentas}
		case "tools/call":
			var p struct {
				Name      string `json:"name"`
				Arguments args   `json:"arguments"`
			}
			var texto string
			err := json.Unmarshal(req.Params, &p)
			if err != nil {
				err = &nucleo.ErroUsuario{Msg: "argumentos inválidos: campo com tipo errado (ex.: para deve ser lista)"}
			} else {
				texto, err = executar(n, p.Name, p.Arguments)
			}
			erro := false
			if err != nil {
				var eu *nucleo.ErroUsuario
				if errors.As(err, &eu) {
					texto = eu.Msg
				} else {
					log.Printf("mcp: %s: %v", p.Name, err)
					texto = "erro interno"
				}
				erro = true
			}
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": texto}}, "isError": erro}
		default:
			rpcErr = map[string]any{"code": -32601, "message": "método não suportado: " + req.Method}
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if rpcErr != nil {
			resp["error"] = rpcErr
		} else {
			resp["result"] = result
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})
}
