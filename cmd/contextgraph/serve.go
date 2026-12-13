package main

import (
	"flag"
	"fmt"
	"os"

	httpadapter "contextgraph/internal/adapter/http"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
	"contextgraph/internal/logging"
)

// runServe implementa `contextgraph serve` (RF-01..RF-08).
func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fs.String("c", "config.yaml", "caminho da config")
	fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro (EC-03):", err)
		os.Exit(1)
	}
	log := logging.New(cfg.LogLevel)
	providers := map[string]core.Provider{cfg.Provider: providerFor(cfg)}
	ic := &core.InterceptorRequisicao{Cfg: cfg, Providers: providers, Pipeline: core.NewPipeline(cfg), Log: log}
	if err := serve(cfg, httpadapter.New(ic, log, version).Handler(), log); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
