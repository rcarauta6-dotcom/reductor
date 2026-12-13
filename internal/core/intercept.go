// Caso de uso central: validar, selecionar provedor, aplicar pipeline.
package core

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"contextgraph/internal/config"
)

// InterceptorRequisicao é o caso de uso da Parte 1 (pass-through).
type InterceptorRequisicao struct {
	Cfg       *config.Config
	Providers map[string]Provider
	Pipeline  Pipeline
	Log       *slog.Logger
}

// ValidarJSON rejeita JSON malformado (gera 400 no adaptador de entrada).
func (i *InterceptorRequisicao) ValidarJSON(raw []byte) error {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("json inválido: %w", err)
	}
	return nil
}

// Model extrai o campo model do corpo (para seleção e logs).
func Model(raw []byte) string {
	var m struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Model
}
