package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustUnmarshal(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal %s: %v", string(raw), err)
	}
	return m
}

func TestTranslateRequestBasic(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [
			{"role": "system", "content": "You are helpful"},
			{"role": "user", "content": "Hello"}
		],
		"temperature": 0.7,
		"max_tokens": 1024,
		"stream": false
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)

	if got["model"] != "claude-3-5-sonnet" {
		t.Errorf("model = %v", got["model"])
	}
	if got["max_tokens"].(float64) != 1024 {
		t.Errorf("max_tokens = %v, quer 1024", got["max_tokens"])
	}
	if got["system"] != "You are helpful" {
		t.Errorf("system = %v", got["system"])
	}
	msgs := got["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("messages len = %d, quer 1", len(msgs))
	}
	msg0 := msgs[0].(map[string]any)
	if msg0["role"] != "user" || msg0["content"] != "Hello" {
		t.Errorf("msg[0] = %v", msg0)
	}
}

func TestTranslateRequestMaxTokensDefault(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "Hi"}]
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	if got["max_tokens"].(float64) != 4096 {
		t.Errorf("max_tokens default = %v, quer 4096", got["max_tokens"])
	}
}

func TestTranslateRequestSystemMultiple(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [
			{"role": "system", "content": "You are helpful"},
			{"role": "system", "content": "Be concise"},
			{"role": "user", "content": "Hi"}
		]
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	blocks, ok := got["system"].([]any)
	if !ok || len(blocks) != 2 {
		t.Errorf("system blocks = %v", got["system"])
	}
}

func TestTranslateRequestImageURL(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [
			{"role": "user", "content": [
				{"type": "text", "text": "What is this?"},
				{"type": "image_url", "image_url": {"url": "data:image/png;base64,iVBORw0KGgo="}}
			]}
		]
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	msgs := got["messages"].([]any)
	content := msgs[0].(map[string]any)["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("content len = %d", len(content))
	}
	img := content[1].(map[string]any)
	if img["type"] != "image" {
		t.Errorf("img type = %v", img["type"])
	}
	src := img["source"].(map[string]any)
	if src["type"] != "base64" || src["media_type"] != "image/png" || src["data"] != "iVBORw0KGgo=" {
		t.Errorf("source = %v", src)
	}
}

func TestTranslateRequestImageHTTP(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [
			{"role": "user", "content": [
				{"type": "image_url", "image_url": {"url": "https://example.com/img.jpg"}}
			]}
		]
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	msgs := got["messages"].([]any)
	content := msgs[0].(map[string]any)["content"].([]any)
	img := content[0].(map[string]any)
	src := img["source"].(map[string]any)
	if src["type"] != "url" || src["url"] != "https://example.com/img.jpg" {
		t.Errorf("source = %v", src)
	}
}

func TestTranslateRequestTools(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "weather?"}],
		"tools": [
			{
				"type": "function",
				"function": {
					"name": "get_weather",
					"description": "Get weather",
					"parameters": {"type": "object", "properties": {"city": {"type": "string"}}}
				}
			}
		],
		"tool_choice": "auto"
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	tools := got["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools len = %d", len(tools))
	}
	tool := tools[0].(map[string]any)
	if tool["name"] != "get_weather" || tool["input_schema"] == nil {
		t.Errorf("tool = %v", tool)
	}
	tc := got["tool_choice"].(map[string]any)
	if tc["type"] != "auto" {
		t.Errorf("tool_choice = %v", tc)
	}
}

func TestTranslateRequestToolChoiceRequired(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "hi"}],
		"tool_choice": "required"
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	tc := got["tool_choice"].(map[string]any)
	if tc["type"] != "any" {
		t.Errorf("tool_choice = %v, quer any", tc)
	}
}

func TestTranslateRequestToolChoiceSpecific(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "hi"}],
		"tool_choice": {"type": "function", "function": {"name": "my_tool"}}
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	tc := got["tool_choice"].(map[string]any)
	if tc["type"] != "tool" || tc["name"] != "my_tool" {
		t.Errorf("tool_choice = %v", tc)
	}
}

func TestTranslateRequestStop(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "hi"}],
		"stop": ["\n\nHuman:", "\n\nAssistant:"]
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	seq := got["stop_sequences"].([]any)
	if len(seq) != 2 || seq[0] != "\n\nHuman:" {
		t.Errorf("stop_sequences = %v", seq)
	}
}

func TestTranslateRequestAssistantToolCalls(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [
			{"role": "user", "content": "weather?"},
			{"role": "assistant", "content": null, "tool_calls": [
				{"id": "call_123", "type": "function", "function": {"name": "get_weather", "arguments": "{\"city\":\"NYC\"}"}}
			]}
		]
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	msgs := got["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages len = %d", len(msgs))
	}
	assistant := msgs[1].(map[string]any)
	content := assistant["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("assistant content len = %d", len(content))
	}
	block := content[0].(map[string]any)
	if block["type"] != "tool_use" || block["name"] != "get_weather" {
		t.Errorf("block = %v", block)
	}
}

func TestTranslateRequestDropsUnsupported(t *testing.T) {
	openai := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "hi"}],
		"n": 2,
		"presence_penalty": 0.5,
		"seed": 42,
		"stream_options": {"include_usage": true},
		"response_format": {"type": "json_object"}
	}`)

	translated, err := translateOpenAIToAnthropic(openai)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	for _, field := range []string{"n", "presence_penalty", "seed", "stream_options", "response_format"} {
		if _, ok := got[field]; ok {
			t.Errorf("campo %q deveria ter sido removido", field)
		}
	}
}

func TestTranslateResponseText(t *testing.T) {
	anthropic := []byte(`{
		"id": "msg_01",
		"type": "message",
		"role": "assistant",
		"model": "claude-3-5-sonnet",
		"content": [{"type": "text", "text": "Hello! How can I help?"}],
		"stop_reason": "end_turn",
		"usage": {"input_tokens": 10, "output_tokens": 20}
	}`)

	translated, err := translateAnthropicToOpenAI(anthropic)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)

	if got["id"] != "chatcmpl-msg_01" {
		t.Errorf("id = %v", got["id"])
	}
	choices := got["choices"].([]any)
	choice := choices[0].(map[string]any)
	if choice["finish_reason"] != "stop" {
		t.Errorf("finish_reason = %v", choice["finish_reason"])
	}
	msg := choice["message"].(map[string]any)
	if msg["content"] != "Hello! How can I help?" {
		t.Errorf("content = %v", msg["content"])
	}
	usage := got["usage"].(map[string]any)
	if usage["prompt_tokens"].(float64) != 10 || usage["completion_tokens"].(float64) != 20 || usage["total_tokens"].(float64) != 30 {
		t.Errorf("usage = %v", usage)
	}
}

func TestTranslateResponseToolUse(t *testing.T) {
	anthropic := []byte(`{
		"id": "msg_02",
		"type": "message",
		"role": "assistant",
		"model": "claude-3-5-sonnet",
		"content": [
			{"type": "text", "text": "Let me check."},
			{"type": "tool_use", "id": "toolu_123", "name": "get_weather", "input": {"city": "NYC"}}
		],
		"stop_reason": "tool_use",
		"usage": {"input_tokens": 15, "output_tokens": 25}
	}`)

	translated, err := translateAnthropicToOpenAI(anthropic)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)

	choices := got["choices"].([]any)
	choice := choices[0].(map[string]any)
	if choice["finish_reason"] != "tool_calls" {
		t.Errorf("finish_reason = %v", choice["finish_reason"])
	}
	msg := choice["message"].(map[string]any)
	if msg["content"] != "Let me check." {
		t.Errorf("content = %v", msg["content"])
	}
	tcs := msg["tool_calls"].([]any)
	if len(tcs) != 1 {
		t.Fatalf("tool_calls len = %d", len(tcs))
	}
	tc := tcs[0].(map[string]any)
	if tc["id"] != "call_toolu_123" || tc["type"] != "function" {
		t.Errorf("tool_call = %v", tc)
	}
	fn := tc["function"].(map[string]any)
	if fn["name"] != "get_weather" || fn["arguments"] != `{"city":"NYC"}` {
		t.Errorf("function = %v", fn)
	}
}

func TestTranslateResponseMaxTokens(t *testing.T) {
	anthropic := []byte(`{
		"id": "msg_03",
		"type": "message",
		"role": "assistant",
		"model": "claude-3-5-sonnet",
		"content": [{"type": "text", "text": "partial"}],
		"stop_reason": "max_tokens",
		"usage": {"input_tokens": 5, "output_tokens": 4096}
	}`)

	translated, err := translateAnthropicToOpenAI(anthropic)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	got := mustUnmarshal(t, translated)
	choice := got["choices"].([]any)[0].(map[string]any)
	if choice["finish_reason"] != "length" {
		t.Errorf("finish_reason = %v, quer length", choice["finish_reason"])
	}
}

func TestTranslateError(t *testing.T) {
	anthropic := []byte(`{
		"type": "error",
		"error": {"type": "invalid_request_error", "message": "model not found"}
	}`)

	got := translateAnthropicError(anthropic)
	parsed := mustUnmarshal(t, got)
	errObj := parsed["error"].(map[string]any)
	if errObj["message"] != "model not found" || errObj["type"] != "invalid_request_error" {
		t.Errorf("error = %v", errObj)
	}
}

func TestStreamTranslationBasic(t *testing.T) {
	events := []string{
		`data: {"type":"message_start","message":{"id":"msg_123","model":"claude-3-5-sonnet","usage":{"input_tokens":10,"output_tokens":1}}}`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello "}}`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"world!"}}`,
		`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":42}}`,
		`data: {"type":"message_stop"}`,
	}

	var out strings.Builder
	sink := func(ev []byte) { out.Write(ev) }
	conv := newAnthropicStreamConverter(sink, true)
	for _, line := range events {
		conv.Feed(line)
	}
	conv.Close()

	result := out.String()
	if !strings.Contains(result, `"role":"assistant"`) {
		t.Error("esperava role assistant no início")
	}
	if !strings.Contains(result, `"content":"Hello "`) {
		t.Error("esperava fragmento 'Hello '")
	}
	if !strings.Contains(result, `"content":"world!"`) {
		t.Error("esperava fragmento 'world!'")
	}
	if !strings.Contains(result, `"finish_reason":"stop"`) {
		t.Error("esperava finish_reason stop")
	}
	if !strings.Contains(result, `"prompt_tokens":10`) || !strings.Contains(result, `"completion_tokens":42`) {
		t.Errorf("esperava usage prompt=10 completion=42, got:\n%s", result)
	}
	if !strings.Contains(result, "data: [DONE]") {
		t.Error("esperava [DONE]")
	}
}
