package canal

import "context"

// Canal manda um texto para um endereço (no Telegram, o chat_id). Novos canais (Zap, WAHA) implementam isto.
type Canal interface {
	Enviar(ctx context.Context, endereco, texto string) error
}
