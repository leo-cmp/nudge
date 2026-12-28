# Nudge

Avisos e lembretes no Telegram para os projetos do Leo. Um servidor só, com painel.

- **Painel:** `NUDGE_URL` (senha única). Agendamentos, histórico, destinatários, projetos e nome do robô.
- **Agente (MCP):** `claude mcp add --scope user --transport http nudge $NUDGE_URL/mcp --header "Authorization: Bearer $MCP_TOKEN"`. Ferramentas: `avisar`, `lembrar`, `listar`, `cancelar`, `destinatarios`. Toda chamada leva `projeto` (nome da pasta do repo; projeto novo aparece sozinho no painel).
- **Código:** `POST $NUDGE_URL/api/avisar` e `/api/lembrar` com `Authorization: Bearer nk_…` (chave gerada em Projetos).

    curl -X POST $NUDGE_URL/api/avisar -H "Authorization: Bearer nk_…" \
      -H "Content-Type: application/json" -d '{"mensagem":"Nova referência iniciada"}'

    curl -X POST $NUDGE_URL/api/lembrar -H "Authorization: Bearer nk_…" \
      -H "Content-Type: application/json" -d '{"mensagem":"Rodar a coleta","cron":"0 9 L * *"}'

Campos: `mensagem` (obrigatório), `para` (nomes; vazio = padrões do projeto), e no `lembrar` exatamente um entre `quando` (ISO-8601, sem fuso = São Paulo) e `cron` (5 campos, fuso São Paulo, `L` no dia do mês = último dia).

## Destinatários

Em Destinatários › Adicionar o painel mostra `/entrar@robo CÓDIGO`. Mande na conversa com o robô ou num grupo em que ele está (vale 30 min).

## Rodar

    cp .env.example .env   # preencha (hash da senha: go run ./cmd/nudge hash-senha)
    make run               # http://localhost:8080
    make test

Deploy: push no `main` publica `ghcr.io/leo-cmp/nudge:latest`; na VPS, `cd /opt/nudge && docker compose pull && docker compose up -d`.
