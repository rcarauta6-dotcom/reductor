package main

import (
	"contextgraph/internal/config"
	"contextgraph/internal/core"

	"contextgraph/internal/adapter/llm"
)

// providerFor monta o adaptador do provedor configurado (decisão D-04).
func providerFor(cfg *config.Config) core.Provider {
	key := cfg.KeyFor(cfg.Provider)
	nonStream, _ := cfg.NonStreamTimeout()
	stream, _ := cfg.StreamTimeout()
	switch cfg.Provider {
	case "anthropic":
		return llm.NewAnthropic(key, cfg.BaseURL, nonStream, stream)
	case "local":
		return llm.NewLocal(cfg.BaseURL, nonStream, stream)
	default:
		return llm.NewOpenAI(cfg.Provider, cfg.BaseURL, key, nonStream, stream)
	}
}
