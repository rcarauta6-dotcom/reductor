package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"net/http"
	"strings"
	"time"
)

const (
	anthropicVersion = "2023-06-01"
	defaultMaxTokens = 4096
)

// translateOpenAIToAnthropic converte requisição OpenAI chat completions
// para Anthropic messages API.
func translateOpenAIToAnthropic(raw []byte) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("requisição vazia")
	}

	out := map[string]any{}

	// model (obrigatório)
	if model, ok := m["model"].(string); ok {
		out["model"] = model
	} else {
		return nil, fmt.Errorf("model obrigatório")
	}

	// max_tokens (obrigatório no Anthropic)
	out["max_tokens"] = extractMaxTokens(m)

	// messages + system
	messages, system := convertMessages(m["messages"])
	if len(messages) > 0 {
		out["messages"] = messages
	}
	if system != nil {
		out["system"] = system
	}

	// stream passthrough
	if v, ok := m["stream"].(bool); ok {
		out["stream"] = v
	}

	// temperature / top_p
	if v, ok := m["temperature"].(float64); ok {
		out["temperature"] = v
	}
	if v, ok := m["top_p"].(float64); ok {
		out["top_p"] = v
	}

	// stop -> stop_sequences
	if stop, ok := m["stop"]; ok {
		out["stop_sequences"] = normalizeStop(stop)
	}

	// tools
	if toolsRaw, ok := m["tools"].([]any); ok {
		out["tools"] = convertTools(toolsRaw)
	}

	// tool_choice
	if tc, ok := m["tool_choice"]; ok {
		out["tool_choice"] = convertToolChoice(tc)
	}

	// Remove campos não suportados pelo Anthropic:
	// n, presence_penalty, frequency_penalty, seed, response_format,
	// user, metadata, stream_options, logprobs, top_logprobs, service_tier

	return json.Marshal(out)
}

func extractMaxTokens(m map[string]any) int {
	// max_tokens
	if v, ok := m["max_tokens"]; ok {
		switch val := v.(type) {
		case float64:
			if int(val) > 0 {
				return int(val)
			}
		case int:
			if val > 0 {
				return val
			}
		}
	}
	// max_completion_tokens (newer OpenAI)
	if v, ok := m["max_completion_tokens"]; ok {
		switch val := v.(type) {
		case float64:
			if int(val) > 0 {
				return int(val)
			}
		case int:
			if val > 0 {
				return val
			}
		}
	}
	return defaultMaxTokens
}

func normalizeStop(stop any) []string {
	switch v := stop.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []any:
		var out []string
		for _, s := range v {
			if str, ok := s.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	case []string:
		var out []string
		for _, s := range v {
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func convertTools(tools []any) []map[string]any {
	var out []map[string]any
	for _, t := range tools {
		if m, ok := t.(map[string]any); ok && m["type"] == "function" {
			if fn, ok := m["function"].(map[string]any); ok {
				params := fn["parameters"]
				if params == nil {
					params = map[string]any{"type": "object", "properties": map[string]any{}}
				}
				out = append(out, map[string]any{
					"name":        fn["name"],
					"description": fn["description"],
					"input_schema": params,
				})
			}
		}
	}
	return out
}

func convertToolChoice(tc any) any {
	switch v := tc.(type) {
	case string:
		if v == "auto" {
			return map[string]any{"type": "auto"}
		}
		if v == "required" {
			return map[string]any{"type": "any"}
		}
		// "none" -> omit
	case map[string]any:
		if t, ok := v["type"].(string); ok && t == "function" {
			if fn, ok := v["function"].(map[string]any); ok {
				if name, ok := fn["name"].(string); ok {
					return map[string]any{"type": "tool", "name": name}
				}
			}
		}
	}
	return nil
}

func convertMessages(raw any) ([]map[string]any, any) {
	msgs, _ := raw.([]any)
	if len(msgs) == 0 {
		return nil, nil
	}

	var systemParts []string
	var out []map[string]any

	for _, msgRaw := range msgs {
		msg, _ := msgRaw.(map[string]any)
		if msg == nil {
			continue
		}

		role, _ := msg["role"].(string)
		role = strings.ToLower(role)

		switch role {
		case "system", "developer":
			systemParts = append(systemParts, extractText(msg["content"]))
		case "user", "assistant":
			m := convertMessage(msg, role)
			if m != nil {
				out = append(out, m)
			}
		}
	}

	// Merge consecutive same-role
	merged := mergeSameRole(out)

	// Primeiro deve ser user
	if len(merged) > 0 && merged[0]["role"] != "user" {
		merged = append([]map[string]any{{"role": "user", "content": " "}}, merged...)
	}

	var sys any
	if len(systemParts) == 1 {
		sys = systemParts[0]
	} else if len(systemParts) > 1 {
		blocks := make([]map[string]any, len(systemParts))
		for i, p := range systemParts {
			blocks[i] = map[string]any{"type": "text", "text": p}
		}
		sys = blocks
	}

	return merged, sys
}

func extractText(content any) string {
	if content == nil {
		return ""
	}
	switch v := content.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, c := range v {
			if mp, ok := c.(map[string]any); ok {
				if t, ok := mp["type"].(string); ok && t == "text" {
					if txt, ok := mp["text"].(string); ok {
						parts = append(parts, txt)
					}
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return fmt.Sprintf("%v", content)
}

func convertMessage(msg map[string]any, role string) map[string]any {
	content := msg["content"]

	if role == "assistant" {
		if toolCalls, ok := msg["tool_calls"].([]any); ok && len(toolCalls) > 0 {
			var blocks []map[string]any
			if txt := extractText(content); txt != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": txt})
			}
			for _, tcRaw := range toolCalls {
				if tc, ok := tcRaw.(map[string]any); ok {
					id, _ := tc["id"].(string)
					if fn, ok := tc["function"].(map[string]any); ok {
						name, _ := fn["name"].(string)
						argsStr, _ := fn["arguments"].(string)
						var input map[string]any
						if err := json.Unmarshal([]byte(argsStr), &input); err != nil {
							input = map[string]any{"_raw": argsStr}
						}
						blocks = append(blocks, map[string]any{
							"type":  "tool_use",
							"id":    id,
							"name":  name,
							"input": input,
						})
					}
				}
			}
			return map[string]any{"role": "assistant", "content": blocks}
		}
	}

	// user/assistant sem tool_calls
	var blocks []map[string]any
	blocks = convertContent(content, role == "user")
	if len(blocks) == 1 && blocks[0]["type"] == "text" {
		return map[string]any{"role": role, "content": blocks[0]["text"]}
	}
	return map[string]any{"role": role, "content": blocks}
}

func convertContent(content any, isUser bool) []map[string]any {
	var blocks []map[string]any
	switch v := content.(type) {
	case string:
		if v != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": v})
		}
	case []any:
		for _, c := range v {
			if mp, ok := c.(map[string]any); ok {
				if t, ok := mp["type"].(string); ok {
					switch t {
					case "text":
						if txt, ok := mp["text"].(string); ok && txt != "" {
							blocks = append(blocks, map[string]any{"type": "text", "text": txt})
						}
					case "image_url":
						if iu, ok := mp["image_url"].(map[string]any); ok {
							if url, ok := iu["url"].(string); ok && url != "" {
								blocks = append(blocks, parseImageURL(url))
							}
						}
					case "input_text":
						if txt, ok := mp["text"].(string); ok && txt != "" {
							blocks = append(blocks, map[string]any{"type": "text", "text": txt})
						}
					}
				}
			}
		}
	}
	return blocks
}

func parseImageURL(url string) map[string]any {
	if strings.HasPrefix(url, "data:") {
		parts := strings.SplitN(url, ",", 2)
		if len(parts) == 2 {
			mime := "image/png"
			if strings.HasPrefix(parts[0], "data:") {
				mimeParts := strings.Split(parts[0][5:], ";")
				if len(mimeParts) > 0 {
					mime = mimeParts[0]
				}
			}
			return map[string]any{
				"type": "image",
				"source": map[string]any{
					"type":      "base64",
					"media_type": mime,
					"data":      parts[1],
				},
			}
		}
	}
	return map[string]any{
		"type": "image",
		"source": map[string]any{
			"type": "url",
			"url":  url,
		},
	}
}

func mergeSameRole(msgs []map[string]any) []map[string]any {
	if len(msgs) <= 1 {
		return msgs
	}
	var out []map[string]any
	out = append(out, msgs[0])
	for i := 1; i < len(msgs); i++ {
		last := out[len(out)-1]
		curr := msgs[i]
		if last["role"] == curr["role"] {
			last["content"] = mergeContent(last["content"], curr["content"])
		} else {
			out = append(out, curr)
		}
	}
	return out
}

func mergeContent(a, b any) any {
	as, aok := a.(string)
	bs, bok := b.(string)
	if aok && bok {
		if as == "" {
			return bs
		}
		if bs == "" {
			return as
		}
		return as + "\n" + bs
	}
	aa, aok := a.([]map[string]any)
	ba, bok := b.([]map[string]any)
	if aok && bok {
		return append(aa, ba...)
	}
	var blocks []map[string]any
	if a != nil {
		if aok {
			blocks = append(blocks, aa...)
		} else if as, ok := a.(string); ok && as != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": as})
		}
	}
	if b != nil {
		if bok {
			blocks = append(blocks, ba...)
		} else if bs, ok := b.(string); ok && bs != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": bs})
		}
	}
	return blocks
}

// ===== Response: Anthropic -> OpenAI =====

type anthropicResponse struct {
	ID         string `json:"id"`
	Model      string `json:"model"`
	Content    []map[string]any `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

type anthropicErrorResponse struct {
	Type  string `json:"type"`
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

func translateAnthropicToOpenAI(raw []byte) ([]byte, error) {
	// Corpo de erro Anthropic: {"type":"error","error":{...}} — detecta
	// explicitamente antes de tentar parsear como sucesso.
	var probe struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &probe); err == nil && probe.Type == "error" {
		return translateAnthropicError(raw), nil
	}

	var ar anthropicResponse
	if err := json.Unmarshal(raw, &ar); err != nil {
		return nil, fmt.Errorf("unmarshal anthropic: %w", err)
	}

	content := ""
	var toolCalls []map[string]any
	for _, block := range ar.Content {
		if t, _ := block["type"].(string); t == "text" {
			if txt, ok := block["text"].(string); ok {
				content += txt
			}
		} else if t, _ := block["type"].(string); t == "tool_use" {
			id, _ := block["id"].(string)
			name, _ := block["name"].(string)
			input := block["input"]
			args, _ := json.Marshal(input)
			toolCalls = append(toolCalls, map[string]any{
				"id":   "call_" + id,
				"type": "function",
				"function": map[string]any{
					"name":      name,
					"arguments": string(args),
				},
			})
		}
	}

	finish := mapFinishReason(ar.StopReason)
	if len(toolCalls) > 0 && finish == "stop" {
		finish = "tool_calls"
	}

	msg := map[string]any{"role": "assistant"}
	if content != "" || len(toolCalls) == 0 {
		msg["content"] = content
	} else {
		msg["content"] = nil
	}
	if len(toolCalls) > 0 {
		msg["tool_calls"] = toolCalls
	}

	resp := map[string]any{
		"id":      "chatcmpl-" + ar.ID,
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   ar.Model,
		"choices": []any{
			map[string]any{
				"index":         0,
				"message":       msg,
				"finish_reason": finish,
				"logprobs":      nil,
			},
		},
		"usage": map[string]any{
			"prompt_tokens":     ar.Usage.InputTokens,
			"completion_tokens": ar.Usage.OutputTokens,
			"total_tokens":      ar.Usage.InputTokens + ar.Usage.OutputTokens,
		},
	}
	return json.Marshal(resp)
}

func mapFinishReason(reason string) string {
	switch reason {
	case "end_turn":
		return "stop"
	case "max_tokens":
		return "length"
	case "stop_sequence":
		return "stop"
	case "tool_use":
		return "tool_calls"
	}
	return "stop"
}

func translateAnthropicError(raw []byte) []byte {
	var ae anthropicErrorResponse
	if err := json.Unmarshal(raw, &ae); err != nil {
		return []byte(fmt.Sprintf(`{"error":{"message":"%s","type":"api_error"}}`, string(raw)))
	}
	return []byte(fmt.Sprintf(`{"error":{"message":"%s","type":"%s"}}`, ae.Error.Message, ae.Error.Type))
}

// ===== Streaming: Anthropic SSE -> OpenAI chunks =====

type anthropicStreamConverter struct {
	sink         func([]byte)
	includeUsage bool
	id           string
	model        string
	inputTokens  int
	outputTokens int
	stopReason   string
	sentFirst    bool
	finished     bool
	toolIndex    int
	blockToTool  map[int]int
}

func newAnthropicStreamConverter(sink func([]byte), includeUsage bool) *anthropicStreamConverter {
	return &anthropicStreamConverter{
		sink:         sink,
		includeUsage: includeUsage,
		blockToTool:  make(map[int]int),
	}
}

func (c *anthropicStreamConverter) Feed(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	// Ignora linhas "event: ...", processa "data: ..."
	if strings.HasPrefix(line, "data:") {
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return
		}
		c.handleData(data)
	}
}

func (c *anthropicStreamConverter) handleData(data string) {
	var evt map[string]any
	if err := json.Unmarshal([]byte(data), &evt); err != nil {
		return
	}

	evtType, _ := evt["type"].(string)
	switch evtType {
	case "message_start":
		if msg, ok := evt["message"].(map[string]any); ok {
			c.id = toString(msg["id"])
			c.model = toString(msg["model"])
			if usage, ok := msg["usage"].(map[string]any); ok {
				c.inputTokens = toInt(usage["input_tokens"])
			}
		}
		c.emitFirstChunk()

	case "content_block_start":
		if index, ok := evt["index"].(float64); ok {
			if cb, ok := evt["content_block"].(map[string]any); ok {
				if t, _ := cb["type"].(string); t == "tool_use" {
					id := toString(cb["id"])
					name := toString(cb["name"])
					c.blockToTool[int(index)] = c.toolIndex
					c.emitToolCallStart(c.toolIndex, id, name)
					c.toolIndex++
				}
			}
		}

	case "content_block_delta":
		if index, ok := evt["index"].(float64); ok {
			if delta, ok := evt["delta"].(map[string]any); ok {
				if dt, _ := delta["type"].(string); dt == "text_delta" {
					if txt, ok := delta["text"].(string); ok && txt != "" {
						c.emitTextDelta(txt)
					}
				} else if dt == "input_json_delta" {
					if pj, ok := delta["partial_json"].(string); ok && pj != "" {
						if idx, ok := c.blockToTool[int(index)]; ok {
							c.emitToolCallArgs(idx, pj)
						}
					}
				}
			}
		}

	case "message_delta":
		if delta, ok := evt["delta"].(map[string]any); ok {
			if sr, ok := delta["stop_reason"].(string); ok {
				c.stopReason = sr
			}
		}
		if usage, ok := evt["usage"].(map[string]any); ok {
			c.outputTokens = toInt(usage["output_tokens"])
		}

	case "message_stop":
		c.finish()

	case "error":
		if err, ok := evt["error"].(map[string]any); ok {
			msg := toString(err["message"])
			typ := toString(err["type"])
			errChunk := fmt.Sprintf(`{"error":{"message":"%s","type":"%s"}}`, msg, typ)
			c.sink([]byte("data: " + errChunk + "\n\n"))
		}
	}
}

func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func toInt(v any) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case int:
		return val
	}
	return 0
}

func (c *anthropicStreamConverter) emitFirstChunk() {
	if c.sentFirst {
		return
	}
	c.sentFirst = true
	chunk := map[string]any{
		"id":      "chatcmpl-" + c.id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   c.model,
		"choices": []any{
			map[string]any{
				"index": 0,
				"delta": map[string]any{"role": "assistant"},
				"finish_reason": nil,
			},
		},
	}
	b, _ := json.Marshal(chunk)
	c.sink([]byte("data: " + string(b) + "\n\n"))
}

func (c *anthropicStreamConverter) emitTextDelta(text string) {
	chunk := map[string]any{
		"id":      "chatcmpl-" + c.id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   c.model,
		"choices": []any{
			map[string]any{
				"index": 0,
				"delta": map[string]any{"content": text},
				"finish_reason": nil,
			},
		},
	}
	b, _ := json.Marshal(chunk)
	c.sink([]byte("data: " + string(b) + "\n\n"))
}

func (c *anthropicStreamConverter) emitToolCallStart(index int, id, name string) {
	chunk := map[string]any{
		"id":      "chatcmpl-" + c.id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   c.model,
		"choices": []any{
			map[string]any{
				"index": 0,
				"delta": map[string]any{
					"tool_calls": []any{
						map[string]any{
							"index": index,
							"id":    "call_" + id,
							"type":  "function",
							"function": map[string]any{"name": name, "arguments": ""},
						},
					},
				},
				"finish_reason": nil,
			},
		},
	}
	b, _ := json.Marshal(chunk)
	c.sink([]byte("data: " + string(b) + "\n\n"))
}

func (c *anthropicStreamConverter) emitToolCallArgs(index int, partial string) {
	chunk := map[string]any{
		"id":      "chatcmpl-" + c.id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   c.model,
		"choices": []any{
			map[string]any{
				"index": 0,
				"delta": map[string]any{
					"tool_calls": []any{
						map[string]any{
							"index": index,
							"function": map[string]any{"arguments": partial},
						},
					},
				},
				"finish_reason": nil,
			},
		},
	}
	b, _ := json.Marshal(chunk)
	c.sink([]byte("data: " + string(b) + "\n\n"))
}

func (c *anthropicStreamConverter) finish() {
	if c.finished {
		return
	}
	c.finished = true

	finish := mapFinishReason(c.stopReason)
	if finish == "" {
		finish = "stop"
	}

	// Chunk final com finish_reason
	chunk := map[string]any{
		"id":      "chatcmpl-" + c.id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   c.model,
		"choices": []any{
			map[string]any{
				"index": 0,
				"delta": map[string]any{},
				"finish_reason": finish,
			},
		},
	}
	b, _ := json.Marshal(chunk)
	c.sink([]byte("data: " + string(b) + "\n\n"))

	// Usage chunk se solicitado
	if c.includeUsage && c.inputTokens > 0 {
		usageChunk := map[string]any{
			"id":      "chatcmpl-" + c.id,
			"object":  "chat.completion.chunk",
			"created": time.Now().Unix(),
			"model":   c.model,
			"choices": []any{},
			"usage": map[string]any{
				"prompt_tokens":     c.inputTokens,
				"completion_tokens": c.outputTokens,
				"total_tokens":      c.inputTokens + c.outputTokens,
			},
		}
		b, _ := json.Marshal(usageChunk)
		c.sink([]byte("data: " + string(b) + "\n\n"))
	}

	c.sink([]byte("data: [DONE]\n\n"))
}

func (c *anthropicStreamConverter) Close() {
	if !c.sentFirst {
		c.emitFirstChunk()
	}
	c.finish()
}

// ===== HTTP helper =====

func doAnthropicRequest(ctx context.Context, client *http.Client, apiKey, baseURL string, body []byte) (*http.Response, error) {
	url := baseURL
	if url == "" {
		url = "https://api.anthropic.com/v1/messages"
	} else {
		url = strings.TrimRight(url, "/")
		if !strings.HasSuffix(url, "/v1/messages") {
			if strings.HasSuffix(url, "/v1") {
				url += "/messages"
			} else {
				url += "/v1/messages"
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", anthropicVersion)
	return client.Do(req)
}
