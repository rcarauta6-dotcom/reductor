package core

import (
	"context"
	"fmt"
)

// ProvedorPara devolve o provedor configurado (Parte 1: um único ativo).
func (i *InterceptorRequisicao) ProvedorPara(_ string) (Provider, error) {
	p, ok := i.Providers[i.Cfg.Provider]
	if !ok {
		return nil, fmt.Errorf("provedor %q não configurado", i.Cfg.Provider)
	}
	return p, nil
}

// AplicarPipeline aplica o pipeline com fail-open: falha interna nunca
// bloqueia — o payload ORIGINAL segue ao provedor (RN-05).
func (i *InterceptorRequisicao) AplicarPipeline(ctx context.Context, raw []byte) []byte {
	out, err := i.Pipeline.Transform(ctx, raw)
	if err != nil {
		i.Log.Warn("pipeline falhou; fail-open: seguindo com payload original", "err", err)
		return raw
	}
	return out
}
