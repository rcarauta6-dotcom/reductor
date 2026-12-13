package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"contextgraph/internal/config"
)

// serve sobe o proxy com shutdown gracioso (EC-05; cancelação de cliente
// já propaga via r.Context() nos adaptadores, EC-06).
func serve(cfg *config.Config, h http.Handler, log *slog.Logger) error {
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("EC-05: porta %s indisponível: %w", cfg.Listen, err)
	}
	log.Info("proxy ativo", "listen", cfg.Listen, "provider", cfg.Provider)
	hs := &http.Server{Handler: h}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(ctx)
	}()
	if err := hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
