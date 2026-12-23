# Nudge: servidor único na VPS, com painel

Data: 23/12/2026 · Status: aprovada pelo Leo em conversa (23/12), aguardando revisão desta spec

## 1. Objetivo

O nudge é o jeito único de o Leo receber avisos e lembretes no Telegram, vindos de qualquer projeto. Em qualquer projeto, basta dizer ao agente "use o nudge para me avisar quando X" ou "me lembre no último dia do mês de Y". Código de projeto (ex.: o coletor do fipe) também manda aviso direto por HTTP.

Roda **um só** nudge, na VPS, sempre ligado. Tem um painel web, só do Leo, para cadastrar quem recebe, ver os agendamentos, o histórico e os projetos conectados.

## 2. Decisões tomadas

| Decisão | Origem |
|---|---|
| Evoluir o nudge que já existe (Go + SQLite + Telegram), não recomeçar. | Leo, 23/12 |
| Um container só na VPS, com o painel embutido no mesmo binário. | Leo, 23/12 |
| O modo `npx`/stdio sai: cada sessão abria um nudge próprio, espalhava `nudge.db` pelas pastas e o agendador morria com a sessão. | Leo, 23/12 |
| Painel com um usuário só: o Leo, por senha. | Leo, 23/12 |
| Recebem avisos pessoas **e grupos** do Telegram. Cada projeto escolhe os seus. | Leo, 23/12 |
| Cadastro de destinatário por **palavra-chave**: o painel mostra uma mensagem com código, alguém manda ao robô (conversa ou grupo) e o chat vira destinatário. Ninguém digita `chat_id`. | Leo, 23/12 |
| O nome do robô no Telegram ("iAgent") é trocado pelo painel. | Leo, 23/12 |
| O envio fica numa camada de canal. Telegram é o único canal agora. | Leo, 23/12 |
| Documentação de uso no iBrain e linha no CLAUDE.md global. | Leo, 23/12 |

## 3. Fora desta spec

- Outros canais: Zap da dizit, WAHA, Meta (coexistence). A camada de canal deixa o lugar pronto; nenhum é feito agora.
- Trocar o aviso de queda do Maps do prospect (`createTelegramAlert`) pelo nudge.
- Outros usuários no painel.
- Trocar o @usuário do robô (o Telegram não permite; só criando outro robô).

## 4. Onde roda

- Container `nudge` na VPS de testes (212.85.17.253), rede `traefik-public`, HTTPS pelo Traefik no domínio que o Leo cria (`NUDGE_URL`).
- Imagem `ghcr.io/leo-cmp/nudge`, publicada pelo workflow que já existe a cada push no `main`.
- SQLite em volume (`/data/nudge.db`). Banco novo: nenhuma migração do formato antigo.
- Fuso de tudo que é data e cron: `America/Sao_Paulo`.
- Variáveis de ambiente:

| Variável | Para quê |
|---|---|
| `NUDGE_URL` | Endereço público (ex.: `https://nudge.exemplo.com.br`). |
| `TELEGRAM_BOT_TOKEN` | Robô do Telegram. |
| `PAINEL_SENHA_HASH` | Hash bcrypt da senha do painel. |
| `MCP_TOKEN` | Chave do Leo para o agente (MCP), 32+ caracteres. |
| `SESSAO_SEGREDO` | Assina o cookie do painel, 32+ caracteres. |
| `DATABASE_URL` | Padrão `/data/nudge.db`. |

`TELEGRAM_DEFAULT_CHAT_ID` sai: quem recebe vem do banco.

## 5. Dados

**destinatarios**: `id`, `nome`, `tipo` (`pessoa` | `grupo`), `canal` (`telegram`), `endereco` (o `chat_id`), `pausado` (bool), `criado_em`.
- `(canal, endereco)` é único. Cadastrar de novo um chat que já existe só reativa e renomeia.

**codigos_entrada**: `codigo` (4 caracteres, sem letras ambíguas), `expira_em` (30 min), `usado_em`, `destinatario_id`.

**projetos**: `id`, `nome` (único, minúsculo, ex.: `fipe`), `chave_hash` (SHA-256 da chave `nk_…`, nula até o Leo gerar uma), `criado_em`, `ultimo_envio_em`.

**projeto_destinatarios**: `projeto_id`, `destinatario_id`. São os padrões do projeto.

**lembretes**: `id`, `projeto_id`, `mensagem`, `tipo` (`unico` | `recorrente`), `quando` (data/hora do próximo envio), `cron` (só recorrente), `para` (lista de `destinatario_id`; vazia = padrões do projeto), `situacao` (`ativo` | `concluido` | `cancelado`), `criado_em`.

**envios**: `id`, `projeto_id`, `lembrete_id` (nulo para aviso imediato), `destinatario_id`, `mensagem`, `situacao` (`enviado` | `falhou`), `tentativas`, `erro`, `criado_em`, `enviado_em`.

## 6. Como os projetos usam

### Pelo agente (MCP)

- Endpoint `POST {NUDGE_URL}/mcp`, Streamable HTTP (resposta JSON, sem SSE), com `Authorization: Bearer {MCP_TOKEN}`.
- Registrado uma vez no Claude Code, escopo de usuário:
  `claude mcp add --scope user --transport http nudge {NUDGE_URL}/mcp --header "Authorization: Bearer …"`
- Ferramentas:

| Ferramenta | Parâmetros | O que faz |
|---|---|---|
| `avisar` | `projeto`, `mensagem`, `para?` | Manda agora. |
| `lembrar` | `projeto`, `mensagem`, `quando?` (ISO-8601) ou `cron?`, `para?` | Agenda um envio único (`quando`) ou recorrente (`cron`). Exatamente um dos dois. |
| `listar` | `projeto?`, `situacao?` (padrão `ativo`) | Lista lembretes, com o próximo envio. |
| `cancelar` | `id` | Cancela um lembrete. |
| `destinatarios` | — | Lista os nomes dos destinatários, para o agente usar em `para`. |

- `projeto`: o nome do repo/pasta (o agente usa o nome da pasta do projeto). Projeto que ainda não existe é criado na hora e aparece no painel.
- `para`: lista de **nomes** de destinatários. Sem `para`, vai para os padrões do projeto. Projeto sem padrões e sem `para`: erro claro "o projeto X não tem destinatários; escolha no painel ou passe `para`".
- Nome desconhecido em `para`: erro com a lista de nomes válidos.

### Pelo código (HTTP)

- `POST /api/avisar` e `POST /api/lembrar`, com `Authorization: Bearer nk_…` (chave do projeto, gerada no painel). O projeto vem da chave; o corpo é o mesmo das ferramentas, sem `projeto`.
- Respostas: `201` com `{ "id": "…" }`; `400` com `{ "erro": "…" }` para dado inválido; `401` sem chave válida.
- Exemplo (coletor do fipe): `curl -X POST {NUDGE_URL}/api/avisar -H "Authorization: Bearer nk_…" -H "Content-Type: application/json" -d '{"mensagem":"Nova referência iniciada: janeiro/2027"}'`.

### Cron

- 5 campos (`min hora dia mês dia-da-semana`) e os atalhos `@daily` etc., no fuso `America/Sao_Paulo`.
- O campo dia do mês aceita `L` = último dia do mês. Ex.: `0 9 L * *` = todo último dia do mês às 9h.
- Cron inválido: erro na criação, nunca depois.

## 7. Envio

- Camada `canal` com uma interface: `Enviar(endereco, texto) error`. Implementação `telegram` agora.
- Formato no Telegram: primeira linha com o projeto em negrito, depois a mensagem. Ex.: **fipe**, quebra de linha, "Nova referência iniciada: janeiro/2027".
- Um envio por destinatário. Destinatário pausado é pulado (não gera envio).
- Falha: tenta de novo em 1 min e em 5 min. Na 3ª falha, o envio fica `falhou` com o erro e aparece no painel. O lembrete recorrente segue para o próximo horário mesmo se um envio falhou.
- Agendador roda a cada 15 s. Lembrete único enviado vira `concluido`; recorrente ganha o próximo `quando`.
- O erro gravado nunca contém o token do robô.

## 8. Cadastro de destinatário por palavra-chave

1. No painel, Destinatários › "Adicionar" abre um modal com a mensagem pronta `/entrar@{usuario_do_robo} {codigo}` e o botão "Copiar".
2. Alguém manda essa mensagem ao robô: na conversa direta ou num grupo em que o robô está. O formato `/comando@robo` chega ao robô mesmo com o modo privacidade do Telegram ligado em grupos.
3. O nudge lê as mensagens do robô sem parar (`getUpdates` com espera longa). Código válido: cria o destinatário com `tipo` (pessoa ou grupo) e nome sugerido (nome da pessoa ou título do grupo), marca o código como usado e responde no chat "Pronto, este chat vai receber os avisos do nudge."
4. O modal, que consulta a cada 2 s, mostra "Chegou: {nome}" com o nome editável e o botão "Salvar".
- Código vencido ou já usado: o robô responde "Código vencido. Gere outro no painel." e nada é criado.
- Mensagens que não são `/entrar` são ignoradas.

## 9. Painel

Telas geradas no servidor (templates Go + htmx), com daisyUI e Tailwind compilados no build da imagem e embutidos no binário. Visual corporativo e limpo, largura total, ações pequenas sempre em modal.

- **Entrar:** só o campo senha. Cookie de sessão assinado, `HttpOnly`, `Secure`, `SameSite=Lax`, 30 dias. 5 tentativas erradas em 15 min bloqueiam o login por 15 min.
- **Agendamentos** (tela inicial): lembretes ativos com projeto, mensagem, próximo envio, recorrência em texto ("todo último dia do mês às 9h"), destinatários e o botão "Cancelar" (confirma em modal).
- **Histórico:** envios do mais novo para o mais antigo, com projeto, destinatário, mensagem, situação e erro. Filtro por projeto e por situação.
- **Destinatários:** lista com nome, tipo, se está pausado e projetos que o usam. Ações: Adicionar (seção 8), Renomear, Pausar/Retomar, Remover (confirma em modal), Testar (manda "Teste do nudge").
- **Projetos:** lista com nome, último envio e destinatários padrão. Ações: escolher destinatários padrão (modal), Gerar chave / Trocar chave (modal; a chave aparece uma vez só, com "Copiar"), Remover projeto (confirma; cancela os lembretes dele).
- **Ajustes:** nome do robô no Telegram (salva por `setMyName`) e o @usuário dele (só leitura).

## 10. Segurança

- Rotas do painel exigem a sessão; formulários com token CSRF.
- `/mcp` exige `MCP_TOKEN`; `/api/*` exige a chave do projeto. Comparação em tempo constante.
- Chave de projeto guardada só como SHA-256.
- `GET /health` é a única rota aberta.

## 11. Documentação e limpeza

- README novo: o que é, como rodar, variáveis, MCP e HTTP.
- Página `nudge` no iBrain (`wiki/`): como pedir ao agente, como usar pelo código, exemplos de cron (incluindo `L`) e onde fica o painel.
- Linha no CLAUDE.md global: "Avisos e lembretes no Telegram: use o nudge (ver `wiki/…/nudge.md` no iBrain)."
- `bin/cli.js`, `package.json`, `.npmignore`, `internal/mcp/stdio.go`, o passo de publicar no npm do `release.yml` e o pacote `@leo-cmp/nudge-mcp` no npm (marcado como `deprecated`) saem.
- Apagar os `nudge.db*` espalhados em `/home/leo` e `/home/leo/Dev/**`.

## 12. Testes

- Banco: criação, unicidade de destinatário e projeto, código de entrada vencido/usado.
- Cron: próximo horário com `L` (meses de 28, 29, 30 e 31 dias), atalhos e fuso.
- Agendador: único vira concluído; recorrente avança; 3 tentativas; pausado é pulado; falha não trava o recorrente.
- Rotas: `/mcp` e `/api/*` recusam sem chave; `para` com nome desconhecido dá erro; projeto novo é criado pelo MCP.
- Cadastro por palavra-chave contra um Telegram falso (servidor HTTP local que imita `getUpdates`/`sendMessage`).
- Painel: login, bloqueio por tentativas, CSRF.

## 13. Pronto quando

- O nudge está no ar no domínio do Leo, com o painel abrindo só com a senha.
- O Leo cadastra a si mesmo e um grupo pela palavra-chave, sem ver `chat_id`.
- Numa sessão do fipe, "me lembre todo último dia do mês às 9h de colocar a coleta para rodar localmente" cria o lembrete, que aparece em Agendamentos com "todo último dia do mês às 9h".
- Um `curl` com a chave do projeto fipe faz chegar "**fipe** / Nova referência iniciada…" no Telegram e o envio aparece no Histórico.
- O nome do robô trocado no painel aparece no Telegram.
- A página no iBrain e a linha no CLAUDE.md global existem, e não sobra nenhum `nudge.db` fora da VPS.
