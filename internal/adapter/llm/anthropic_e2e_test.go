package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newAnthropicStub sobe um upstream Anthropic fake:
//   - POST /v1/messages -> valida o corpo traduzido e devolve resposta Anthropic
//   - GET  /v1/models   -> catálogo Anthropic
//
// Retorna o servidor e um ponteiro para o último corpo de requisição capturado.
func newAnthropicStub(t *testing.T) (*httptest.Server, *[]byte) {
	t.Helper()
	lastBody := &[]byte{}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("anthropic-version = %q", r.Header.Get("anthropic-version"))
		}
		body, _ := io.ReadAll(r.Body)
		*lastBody = body
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("corpo traduzido não é JSON: %v\n%s", err, body)
		}
		stream, _ := req["stream"].(bool)
		w.Header().Set("Content-Type", "application/json")
		if stream {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "event: message_start\n")
			io.WriteString(w, "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_123\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-3-5-sonnet\",\"content\":[],\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\n")
			io.WriteString(w, "event: content_block_start\n")
			io.WriteString(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
			io.WriteString(w, "event: content_block_delta\n")
			io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello \"}}\n\n")
			io.WriteString(w, "event: content_block_delta\n")
			io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"world!\"}}\n\n")
			io.WriteString(w, "event: content_block_stop\n")
			io.WriteString(w, "data: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
			io.WriteString(w, "event: message_delta\n")
			io.WriteString(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null},\"usage\":{\"output_tokens\":42}}\n\n")
			io.WriteString(w, "event: message_stop\n")
			io.WriteString(w, "data: {\"type\":\"message_stop\"}\n\n")
			return
		}
		io.WriteString(w, `{"id":"msg_123","type":"message","role":"assistant","model":"claude-3-5-sonnet","content":[{"type":"text","text":"Hello world!"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":42}}`)
	})
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":[{"id":"claude-3-5-sonnet","type":"model","display_name":"Claude 3.5 Sonnet"},{"id":"claude-3-haiku","type":"model","display_name":"Claude 3 Haiku"}], "has_more": false, "first_id": "claude-3-5-sonnet", "last_id": "claude-3-haiku"}`)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, lastBody
}

func TestAnthropicInvokeE2E(t *testing.T) {
	up, lastBody := newAnthropicStub(t)
	p := NewAnthropic("test-key", up.URL, 0, 0)

	openaiBody := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [
			{"role": "system", "content": "You are helpful"},
			{"role": "user", "content": "Hello"}
		],
		"stream": false,
		"max_tokens": 1024
	}`)

	out, status, err := p.Invoke(context.Background(), openaiBody)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if status != 200 {
		t.Fatalf("status = %d", status)
	}

	// Corpo que chegou ao upstream deve ser Anthropic (system no topo, messages user)
	var sent map[string]any
	if err := json.Unmarshal(*lastBody, &sent); err != nil {
		t.Fatalf("corpo enviado: %v", err)
	}
	if sent["system"] != "You are helpful" {
		t.Errorf("system = %v", sent["system"])
	}
	msgs := sent["messages"].([]any)
	if len(msgs) != 1 || msgs[0].(map[string]any)["role"] != "user" {
		t.Errorf("messages = %v", msgs)
	}
	if sent["max_tokens"].(float64) != 1024 {
		t.Errorf("max_tokens = %v", sent["max_tokens"])
	}

	// Resposta deve ser OpenAI
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("resposta: %v\n%s", err, out)
	}
	if got["id"] != "chatcmpl-msg_123" {
		t.Errorf("id = %v", got["id"])
	}
	choice := got["choices"].([]any)[0].(map[string]any)
	if choice["finish_reason"] != "stop" {
		t.Errorf("finish_reason = %v", choice["finish_reason"])
	}
	msg := choice["message"].(map[string]any)
	if msg["content"] != "Hello world!" {
		t.Errorf("content = %v", msg["content"])
	}
	usage := got["usage"].(map[string]any)
	if usage["prompt_tokens"].(float64) != 10 || usage["completion_tokens"].(float64) != 42 {
		t.Errorf("usage = %v", usage)
	}
}

func TestAnthropicInvokeStreamE2E(t *testing.T) {
	up, _ := newAnthropicStub(t)
	p := NewAnthropic("test-key", up.URL, 0, 0)

	body := []byte(`{
		"model": "claude-3-5-sonnet",
		"messages": [{"role": "user", "content": "Hello"}],
		"stream": true,
		"stream_options": {"include_usage": true}
	}`)

	var out strings.Builder
	sink := func(ev []byte) { out.Write(ev) }
	if err := p.InvokeStream(context.Background(), body, sink); err != nil {
		t.Fatalf("InvokeStream: %v", err)
	}
	result := out.String()

	// Chunks OpenAI
	if !strings.Contains(result, `"object":"chat.completion.chunk"`) {
		t.Errorf("esperava chunks chat.completion.chunk:\n%s", result)
	}
	if !strings.Contains(result, `"role":"assistant"`) {
		t.Error("esperava chunk inicial com role assistant")
	}
	if !strings.Contains(result, `"content":"Hello "`) || !strings.Contains(result, `"content":"world!"`) {
		t.Errorf("esperava fragmentos de texto:\n%s", result)
	}
	if !strings.Contains(result, `"finish_reason":"stop"`) {
		t.Error("esperava finish_reason stop")
	}
	// usage chunk (include_usage solicitado)
	if !strings.Contains(result, `"prompt_tokens":10`) || !strings.Contains(result, `"completion_tokens":42`) {
		t.Errorf("esperava usage prompt=10 completion=42:\n%s", result)
	}
	// [DONE] único (regressão do guard finished)
	if n := strings.Count(result, "data: [DONE]"); n != 1 {
		t.Errorf("esperava exatamente 1 [DONE], got %d\n%s", n, result)
	}
	// Nenhum evento Anthropic vazando
	if strings.Contains(result, "event: message_start") {
		t.Error("eventos Anthropic não devem vazar para o cliente")
	}
}

func TestAnthropicListModelsE2E(t *testing.T) {
	up, _ := newAnthropicStub(t)
	p := NewAnthropic("test-key", up.URL, 0, 0)

	body, status, err := p.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if status != 200 {
		t.Fatalf("status = %d", status)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("json: %v", err)
	}
	data := got["data"].([]any)
	if len(data) != 2 {
		t.Fatalf("data len = %d", len(data))
	}
	m0 := data[0].(map[string]any)
	if m0["id"] != "claude-3-5-sonnet" || m0["object"] != "model" || m0["owned_by"] != "anthropic" {
		t.Errorf("model = %v", m0)
	}
}
