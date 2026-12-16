package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	httpadapter "contextgraph/internal/adapter/http"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
	"contextgraph/internal/graph"
	"contextgraph/internal/logging"
	"contextgraph/internal/metering"
)

// pipelinePara escolhe o pipeline: com graph_path configurado usa o L1
// sobre o grafo SQLite; senão mantém o comportamento atual (smart/trunc/noop).
func pipelinePara(cfg *config.Config, log *slog.Logger) core.Pipeline {
	if cfg == nil || cfg.Reduce.GraphPath == "" {
		return core.NewPipeline(cfg)
	}
	repo, err := graph.AbrirSQLite(cfg.Reduce.GraphPath)
	if err != nil {
		log.Warn("graph: falha ao abrir SQLite; usando pipeline determinístico", "err", err)
		return core.NewPipeline(cfg)
	}
	pol := metering.PoliticaPadrao()
	// Gatilho a partir do ThresholdTokens não se aplica ao %; mantém 70%.
	return core.NovoGrafoPipeline(repo, pol, metering.NovoContador(), cfg.Reduce)
}

// runServe implementa `contextgraph serve` (RF-01..RF-08): imprime o erro
// e sai com código 1 em caso de falha (config inválida ou porta ocupada).
func runServe(args []string) {
	if code := runServeE(args); code != 0 {
		os.Exit(code)
	}
}

// runServeE é o corpo de runServe retornando o código de saída (testabilidade).
func runServeE(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fs.String("c", "config.yaml", "caminho da config")
	fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro (EC-03):", err)
		return 1
	}
	log := logging.New(cfg.LogLevel)
	providers := map[string]core.Provider{cfg.Provider: providerFor(cfg)}
	pipeline := pipelinePara(cfg, log)
	ic := &core.InterceptorRequisicao{Cfg: cfg, Providers: providers, Pipeline: pipeline, Log: log}
	if err := serve(cfg, httpadapter.New(ic, log, version).Handler(), log); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		return 1
	}
	return 0
}
