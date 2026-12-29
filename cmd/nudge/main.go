package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/leomaciel/nudge/internal/api"
	"github.com/leomaciel/nudge/internal/canal"
	"github.com/leomaciel/nudge/internal/config"
	"github.com/leomaciel/nudge/internal/entrada"
	"github.com/leomaciel/nudge/internal/mcp"
	"github.com/leomaciel/nudge/internal/nucleo"
	"github.com/leomaciel/nudge/internal/painel"
	"github.com/leomaciel/nudge/internal/store"
	"github.com/leomaciel/nudge/internal/telegram"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-senha" {
		fmt.Fprint(os.Stderr, "Senha: ")
		senha, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		h, err := bcrypt.GenerateFromPassword([]byte(strings.TrimSpace(senha)), bcrypt.DefaultCost)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("PAINEL_SENHA_HASH='%s'\n", h)
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	s, err := store.Abrir(cfg.Banco)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	tg := telegram.Novo(cfg.BotToken)
	n := &nucleo.Nucleo{S: s, Canais: map[string]canal.Canal{"telegram": tg}, Agora: func() time.Time { return time.Now().In(store.Fuso) }}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				n.Tick()
			}
		}
	}()
	go entrada.Rodar(ctx, tg, s, n.Agora)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.Handle("/mcp", mcp.Handler(n, cfg.MCPToken))
	mux.Handle("/api/", api.Handler(n))
	mux.Handle("/", painel.Novo(n, tg, cfg.SenhaHash, cfg.SessaoSegredo))

	srv := &http.Server{Addr: ":" + cfg.Porta, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("nudge ouvindo em :%s (%s)", cfg.Porta, cfg.URL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(sh)
}
