// Lista de modelos do proxy (endpoint /v1/models).
package core

import (
	"context"
	"encoding/json"
)

// ListModels devolve a lista de modelos do provedor ativo no formato
// OpenAI. Se o provedor não implementar ListModels, retorna lista vazia
// válida (object/list com data vazio) em vez de erro — clientes como
// OpenCode aceitam bem quando o upstream não expõe catálogo.
func (i *InterceptorRequisicao) ListModels(ctx context.Context) ([]byte, int, error) {
	p, err := i.ProvedorPara("")
	if err != nil {
		return nil, 503, err
	}
	if lm, ok := p.(interface {
		ListModels(ctx context.Context) ([]byte, int, error)
	}); ok {
		body, status, err := lm.ListModels(ctx)
		if err == nil {
			return body, status, nil
		}
		// upstream sem /models ou erro transitório: devolve lista vazia compatível
		return emptyModelList(), 200, nil
	}
	return emptyModelList(), 200, nil
}

func emptyModelList() []byte {
	b, _ := json.Marshal(map[string]any{
		"object": "list",
		"data":   []any{},
	})
	return b
}

// SanitizeModelList garante que o corpo devolvido é uma lista OpenAI
// válida {object:"list", data:[{id,object,created,owned_by}, ...]};
// caso contrário devolve lista vazia.
func SanitizeModelList(body []byte) []byte {
	var m struct {
		Object string `json:"object"`
		Data   []any  `json:"data"`
	}
	if err := json.Unmarshal(body, &m); err != nil || m.Data == nil {
		return emptyModelList()
	}
	if m.Object == "" {
		m.Object = "list"
	}
	b, _ := json.Marshal(map[string]any{"object": m.Object, "data": wrapModels(m.Data)})
	return b
}

func wrapModels(data []any) []map[string]any {
	out := make([]map[string]any, 0, len(data))
	for _, d := range data {
		if mm, ok := d.(map[string]any); ok {
			out = append(out, wrapOneModel(mm))
		}
	}
	return out
}

func wrapOneModel(mm map[string]any) map[string]any {
	id := ""
	if v, ok := mm["id"].(string); ok {
		id = v
	}
	created := 0.0
	if v, ok := mm["created"].(float64); ok {
		created = v
	}
	owned := "contextgraph"
	if v, ok := mm["owned_by"].(string); ok && v != "" {
		owned = v
	}
	return map[string]any{
		"id":       id,
		"object":   "model",
		"created":  int64(created),
		"owned_by": owned,
	}
}
