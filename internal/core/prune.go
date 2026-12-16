package core

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"contextgraph/internal/config"
)

// contentMass mede a massa (runas) do conteúdo de uma mensagem, usada como
// proxy determinístico de tamanho. Aceita content como string ou array de
// partes (multipart), somando os campos "text" de cada parte.
func contentMass(content any) int {
	switch v := content.(type) {
	case string:
		return utf8.RuneCountInString(v)
	case []any:
		total := 0
		for _, p := range v {
			switch t := p.(type) {
			case string:
				total += utf8.RuneCountInString(t)
			case map[string]any:
				if txt, ok := t["text"].(string); ok {
					total += utf8.RuneCountInString(txt)
				}
			}
		}
		return total
	default:
		b, _ := json.Marshal(content)
		return utf8.RuneCount(b)
	}
}

// truncateWord corta um texto a no máximo n runas, sempre terminando em
// fronteira de palavra (A4): nunca deixa meio-palavra. Se n já cai numa
// fronteira natural, preserva; senão recua até o último espaço. Sem espaço
// nos primeiros n runas (token único, URL, identificador), corta na brava.
// Determinístico: mesma entrada -> mesma saída.
func truncateWord(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if unicode.IsSpace(r[n]) {
		return string(r[:n]) // fronteira exata
	}
	seg := r[:n]
	for i := n - 1; i >= 1; i-- {
		if unicode.IsSpace(seg[i]) {
			return string(seg[:i])
		}
	}
	return string(seg) // sem fronteira: token único, corte bruto
}

// truncateContent reduz o conteúdo de uma mensagem a no máximo budget runas.
// Para content string: corta o texto. Para array de partes: remove partes do
// começo até caber no orçamento, truncando a última que estourar.
func truncateContent(content any, budget int) any {
	switch v := content.(type) {
	case string:
		return truncateWord(v, budget)
	case []any:
		out := make([]any, 0, len(v))
		remaining := budget
		for _, p := range v {
			if remaining <= 0 {
				break
			}
			switch t := p.(type) {
			case map[string]any:
				txt, _ := t["text"].(string)
				m := utf8.RuneCountInString(txt)
				if m <= remaining {
					out = append(out, p)
					remaining -= m
				} else {
					t["text"] = truncateWord(txt, remaining)
					out = append(out, t)
					remaining = 0
				}
			default:
				out = append(out, p)
			}
		}
		return out
	default:
		return content
	}
}

// messageMass mede a massa (runas) de uma mensagem inteira: content (string
// ou partes multipart) + arguments dos tool_calls. Contar arguments torna o
// orçamento realista — em loops de agente, a chamada das ferramentas é o que
// mais infla o payload (RN-A1).
func messageMass(mm map[string]any) int {
	m := contentMass(mm["content"])
	if tcs, ok := mm["tool_calls"].([]any); ok {
		for _, tc := range tcs {
			tcm, ok := tc.(map[string]any)
			if !ok {
				continue
			}
			fn, ok := tcm["function"].(map[string]any)
			if !ok {
				continue
			}
			if args, ok := fn["arguments"].(string); ok {
				m += utf8.RuneCountInString(args)
			}
		}
	}
	return m
}

// toolCallIDs devolve os ids de tool_call de uma mensagem assistant.
func toolCallIDs(mm map[string]any) []string {
	tcs, ok := mm["tool_calls"].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, tc := range tcs {
		t, ok := tc.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := t["id"].(string); ok && id != "" {
			out = append(out, id)
		}
	}
	return out
}

// toolResultID devolve o tool_call_id de uma mensagem role:"tool".
func toolResultID(mm map[string]any) string {
	if id, ok := mm["tool_call_id"].(string); ok {
		return id
	}
	return ""
}

// reconcileToolRefs aplica a invariante de transcript (RN-A1): um
// tool_call e o tool result correspondente sobrevivem JUNTOS ou caem
// JUNTOS — nunca fica referência pendurada. Remove tool results sem call,
// calls sem result, e mensagens assistant que ficaram vazias (sem content
// e sem tool_calls). Determinístico: mesma entrada -> mesma saída.
func reconcileToolRefs(msgs []any) []any {
	calls := map[string]bool{}
	results := map[string]bool{}
	for _, a := range msgs {
		mm, ok := a.(map[string]any)
		if !ok {
			continue
		}
		role, _ := mm["role"].(string)
		switch role {
		case "assistant":
			for _, id := range toolCallIDs(mm) {
				calls[id] = true
			}
		case "tool":
			if id := toolResultID(mm); id != "" {
				results[id] = true
			}
		}
	}
	// par sobrevive apenas se call E result estão presentes
	keep := func(id string) bool { return calls[id] && results[id] }

	out := make([]any, 0, len(msgs))
	for _, a := range msgs {
		mm, ok := a.(map[string]any)
		if !ok {
			out = append(out, a)
			continue
		}
		role, _ := mm["role"].(string)
		switch role {
		case "assistant":
			if tcs, has := mm["tool_calls"].([]any); has && len(tcs) > 0 {
				filtered := make([]any, 0, len(tcs))
				for _, tc := range tcs {
					if t, ok := tc.(map[string]any); ok {
						if id, ok := t["id"].(string); ok && keep(id) {
							filtered = append(filtered, tc)
						}
					}
				}
				if len(filtered) == 0 {
					delete(mm, "tool_calls")
				} else {
					mm["tool_calls"] = filtered
				}
			}
			if _, has := mm["tool_calls"]; has {
				out = append(out, mm) // ainda tem tool_calls válidos
				continue
			}
			// sem tool_calls: mantém só se ainda tem content
			empty := true
			if c := mm["content"]; c != nil {
				if s, ok := c.(string); ok {
					empty = strings.TrimSpace(s) == ""
				} else {
					empty = false
				}
			}
			if !empty {
				out = append(out, mm)
			}
		case "tool":
			id := toolResultID(mm)
			if id != "" && keep(id) {
				out = append(out, mm)
			}
		default:
			out = append(out, mm)
		}
	}
	return out
}

// PruneBody aplica a poda determinística ao corpo de chat completions.
//
// Regra: proteger system (se KeepSystem) e os últimos KeepRecent turnos
// não-system; abatendo o contexto restante ("old") em Percent% do payload,
// do mais antigo pro mais recente, apenas quando o prompt estimado
// (chars/4) passar de ThresholdTokens. Todos os campos além de "messages"
// (model, stream, temperature, tools...) são preservados.
//
// Devolve (corpoModificado, mudou). Em qualquer falha, devolve o corpo
// original e false (fail-open, RN-05).
func PruneBody(raw []byte, r config.Reduce) ([]byte, bool) {
	if !r.Enabled {
		return raw, false
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return raw, false
	}
	msgsAny, ok := body["messages"].([]any)
	if !ok || len(msgsAny) == 0 {
		return raw, false
	}

	type msg struct {
		role    string
		content any
		mass    int
	}
	ms := make([]msg, 0, len(msgsAny))
	total := 0
	for _, a := range msgsAny {
		mm, ok := a.(map[string]any)
		if !ok {
			return raw, false
		}
		role, _ := mm["role"].(string)
		content := mm["content"]
		mass := messageMass(mm)
		ms = append(ms, msg{role, content, mass})
		total += mass
	}

	if estimativaTokens(raw, body, total, r) <= r.ThresholdTokens {
		return raw, false // prompt curto: nada a reduzir
	}

	target := int(float64(total) * float64(100-r.Percent) / 100.0)

	// posição não-system de cada índice (para proteger os últimos KeepRecent)
	nsCount := 0
	nsPos := make([]int, len(ms))
	for i := range ms {
		if ms[i].role != "system" {
			nsPos[i] = nsCount
			nsCount++
		} else {
			nsPos[i] = -1
		}
	}
	isProtected := func(i int) bool {
		if ms[i].role == "system" && r.KeepSystem {
			return true
		}
		if r.KeepRecent <= 0 || nsPos[i] < 0 {
			return false
		}
		return nsPos[i] >= nsCount-r.KeepRecent
	}

	protected := 0
	for i := range ms {
		if isProtected(i) {
			protected += ms[i].mass
		}
	}
	oldBudget := target - protected
	if oldBudget < 0 {
		oldBudget = 0
	}

	// decisão por índice: 0 = manter, -1 = descartar, >0 = truncar a N
	decision := make([]int, len(ms))
	remaining := oldBudget
	for i := len(ms) - 1; i >= 0; i-- {
		if isProtected(i) {
			continue
		}
		switch {
		case ms[i].mass <= remaining:
			remaining -= ms[i].mass // mantém inteiro
		case remaining > 0:
			decision[i] = remaining // truncar a este restante
			remaining = 0
		default:
			decision[i] = -1 // descartar
		}
	}

	rebuilt := make([]any, 0, len(ms))
	for i := range ms {
		if decision[i] == -1 {
			continue
		}
		mm := msgsAny[i].(map[string]any)
		if decision[i] > 0 {
			mm["content"] = truncateContent(ms[i].content, decision[i])
		}
		rebuilt = append(rebuilt, mm)
	}

	body["messages"] = reconcileToolRefs(rebuilt)
	out, err := json.Marshal(body)
	if err != nil {
		return raw, false
	}
	if string(out) == string(raw) {
		return raw, false
	}
	return out, true
}
