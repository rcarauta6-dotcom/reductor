package core

import (
	"sync"

	"contextgraph/internal/config"
	"contextgraph/internal/metering"
)

// estimativaTokens devolve a estimativa de tokens do corpo para o gate
// ThresholdTokens: medição real (tiktoken) quando Metering está ligado;
// estimativa histórica chars/4 (massa de runas) caso contrário.
func estimativaTokens(raw []byte, body map[string]any, totalMass int, r config.Reduce) int {
	if !r.Enabled || !r.Metering {
		return totalMass / 4
	}
	msgs := mensagensParaMetering(body)
	if len(msgs) == 0 {
		return totalMass / 4
	}
	modelo, _ := body["model"].(string)
	return contadorGlobal.Medir(msgs, modelo)
}

var contadorGlobal = metering.NovoContador()

var _ = sync.Once{}

// mensagensParaMetering converte messages[] do corpo para metering.Mensagem.
func mensagensParaMetering(body map[string]any) []metering.Mensagem {
	rawMsgs, ok := body["messages"].([]any)
	if !ok {
		return nil
	}
	out := make([]metering.Mensagem, 0, len(rawMsgs))
	for _, a := range rawMsgs {
		mm, ok := a.(map[string]any)
		if !ok {
			continue
		}
		role, _ := mm["role"].(string)
		out = append(out, metering.Mensagem{Role: role, Content: contentText(mm["content"])})
	}
	return out
}
