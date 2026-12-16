package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdlog "log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"contextgraph/internal/config"
)

// serve sobe o proxy e NUNCA encerra sozinho: só sai com SIGINT/SIGTERM
// explícito do usuário (Ctrl+C, kill). Qualquer outra falha (porta
// ocupada, erro de Serve, panic do listener) é logada e retentada com
// backoff crescente até o sinal chegar — o proxy fica aberto ad
// infinitum, a menos que o usuário desligue.
//
// SIGPIPE é ignorado: quando stdout/stderr é um pipe cujo leitor fechou
// (ex.: `serve | head`, sessão do agente que morre, terminal fechado),
// um write em fd 1/2 dispara SIGPIPE, que por padrão mata o processo Go
// sem log nenhum — era assim que o proxy "fechava na primeira chamada".
// SIGHUP também é ignorado: fechar o terminal/sessão não pode derrubar
// um proxy iniciado via setup (o filho sai desacoplado com conexão
// própria — ver spawnServe).
func serve(cfg *config.Config, h http.Handler, log *slog.Logger) error {
	signal.Ignore(syscall.SIGPIPE, syscall.SIGHUP)
	defer signal.Stop(makeIgnoreChan())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	backoff := 200 * time.Millisecond
	const maxBackoff = 5 * time.Second
	// Porta ocupada no PRIMEIRO ciclo é erro de arranque mesmo (EC-05):
	// devolve na hora para `serve` sair com código 1 em vez de girar em
	// retry infinito — o supervisor só assume depois que já serviu uma vez.
	// (Com dois proxies na mesma porta, não existe "nunca morre" legítimo:
	// há um erro de configuração humana a reportar.)
	primeiroCiclo := true

	for {
		err := serveUmaVez(cfg, h, log, sig)
		if err == nil { // shutdown gracioso via sinal
			return nil
		}
		if encerrando(sig) {
			return nil
		}
		if primeiroCiclo && ehPortaOcupada(err) {
			return err
		}
		primeiroCiclo = false
		log.Error("proxy caiu; reiniciando em instantes (o proxy nao morre sozinho)",
			"err", err, "retry_em", backoff)
		select {
		case <-sig:
			return nil
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

// makeIgnoreChan devolve um canal fantasma só para o signal.Stop de
// cleanup da chamada signal.Ignore acima (par não documentado, mas é o
// idiomático para reverter um Ignore).
func makeIgnoreChan() chan os.Signal {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGPIPE, syscall.SIGHUP)
	return c
}

// encerrando indica se já chegou SIGINT/SIGTERM para este serve.
func encerrando(sig chan os.Signal) bool {
	select {
	case <-sig:
		return true
	default:
		return false
	}
}

// ehPortaOcupada distingue EADDRINUSE; a mensagem é logada e o loop
// retenta (não é fatal hoje) — mantida para o log ser legível.
func ehPortaOcupada(err error) bool {
	return err != nil && strings.Contains(err.Error(), "address already in use")
}

// serveUmaVez executa um ciclo listen→serve; devolve nil no shutdown
// gracioso por sinal, ou o erro para o supervisor (serve) decidir.
func serveUmaVez(cfg *config.Config, h http.Handler, log *slog.Logger, sig chan os.Signal) error {
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		if ehPortaOcupada(err) {
			return fmt.Errorf("EC-05: porta %s indisponível: %w", cfg.Listen, err)
		}
		return fmt.Errorf("EC-05: porta %s indisponível: %w", cfg.Listen, err)
	}
	log.Info("proxy ativo", "listen", cfg.Listen, "provider", cfg.Provider)
	hs := &http.Server{
		Handler:  h,
		ErrorLog: stdlog.New(slogWriter{log}, "", 0),
	}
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

// slogWriter adapta slog.Logger à io.Writer exigida pelo log.Logger do
// http.Server, cujos erros de listener (Accept temporário, timeouts)
// antes iam para o stderr bruto — pipe fechado = SIGPIPE = processo morto.
type slogWriter struct{ l *slog.Logger }

// Write implementa io.Writer; cada linha vira um log de erro estruturado.
func (w slogWriter) Write(p []byte) (int, error) {
	w.l.Error("http: " + strings.TrimSpace(string(p)))
	return len(p), nil
}
