package main

import (
	"log"
	"net/http"

	"github.com/leomaciel/nudge/internal/config"
	"github.com/leomaciel/nudge/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	s, err := store.Abrir(cfg.Banco)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	log.Fatal(http.ListenAndServe(":"+cfg.Porta, mux))
}
