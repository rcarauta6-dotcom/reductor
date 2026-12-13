package core

import (
	"context"

	"contextgraph/internal/config"
)

// PrunePipeline é a implementação determinística da redução de contexto
// (Parte 3), roteando pelo modo configurado ("trunc" | "smart"). Em falha
// interna devolve o corpo original (fail-open).
type PrunePipeline struct {
	R config.Reduce
}

// Transform aplica a redução e devolve o corpo a enviar ao upstream.
func (p PrunePipeline) Transform(_ context.Context, req []byte) ([]byte, error) {
	out, _ := ReduceRaw(req, p.R)
	return out, nil // ReduceRaw já é fail-open; nunca retorna erro
}

// NewPipeline escolhe o pipeline conforme a config: poda quando
// reduce.enabled, senão o pass-through (NoopPipeline).
func NewPipeline(cfg *config.Config) Pipeline {
	if cfg != nil && cfg.Reduce.Enabled {
		return PrunePipeline{R: cfg.Reduce}
	}
	return NoopPipeline{}
}
