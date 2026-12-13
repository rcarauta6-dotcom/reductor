package http

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"contextgraph/internal/adapter/llm"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
)

// newAnthropicUpstream sobe um upstream Anthropic fake para E2E HTTP.
func newAnthropicUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		stream, _ := req["stream"].(bool)
		if req["system"] != "You are helpful" {
			t.Errorf("upstream: system = %v (esperava tradução)", req["system"])
		}
		if stream {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "event: message_start\n")
			io.WriteString(w, "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_e2e\",\"model\":\"claude-3-5-sonnet\",\"usage\":{\"input_tokens\":7,\"output_tokens\":1}}}\n\n")
			io.WriteString(w, "event: content_block_delta\n")
			io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"streamed!\"}}\n\n")
			io.WriteString(w, "event: message_delta\n")
			io.WriteString(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":9}}\n\n")
			io.WriteString(w, "event: message_stop\n")
			io.WriteString(w, "data: {\"type\":\"message_stop\"}\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_e2e","type":"message","role":"assistant","model":"claude-3-5-sonnet","content":[{"type":"text","text":"hello from anthropic"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":9}}`)
	})
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":[{"id":"claude-3-5-sonnet","type":"model"}]}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newAnthropicProxy(t *testing.T, upURL string) (*httptest.Server, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(buf, nil))
	ic := &core.InterceptorRequisicao{
		Cfg:       &config.Config{Provider: "anthropic", BaseURL: upURL, Listen: config.DefaultListen},
		Providers: map[string]core.Provider{"anthropic": llm.NewAnthropic("test-key", upURL, 0, 0)},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	ts := httptest.NewServer(New(ic, log, "test").Handler())
	t.Cleanup(ts.Close)
	return ts, buf
}

// TestAnthropicChatE2E: cliente OpenAI -> proxy -> Anthropic fake -> resposta OpenAI (não-stream).
func TestAnthropicChatE2E(t *testing.T) {
	up := newAnthropicUpstream(t)
	ts, buf := newAnthropicProxy(t, up.URL)

	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"claude-3-5-sonnet","messages":[{"role":"system","content":"You are helpful"},{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, corpo = %s", resp.StatusCode, body)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("json: %v\n%s", err, body)
	}
	choice := got["choices"].([]any)[0].(map[string]any)
	msg := choice["message"].(map[string]any)
	if msg["content"] != "hello from anthropic" {
		t.Errorf("content = %v", msg["content"])
	}
	if choice["finish_reason"] != "stop" {
		t.Errorf("finish_reason = %v", choice["finish_reason"])
	}
	// log deve capturar tokens e provedor anthropic
	out := buf.String()
	for _, want := range []string{`"prompt_tokens":7`, `"completion_tokens":9`, `"provider":"anthropic"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log nao contem %s\nlog: %s", want, out)
		}
	}
}

// TestAnthropicStreamE2E: cliente OpenAI -> proxy -> Anthropic fake -> chunks OpenAI (stream).
func TestAnthropicStreamE2E(t *testing.T) {
	up := newAnthropicUpstream(t)
	ts, buf := newAnthropicProxy(t, up.URL)

	req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"claude-3-5-sonnet","stream":true,"messages":[{"role":"system","content":"You are helpful"},{"role":"user","content":"hi"}]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)

	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, corpo = %s", resp.StatusCode, text)
	}
	if !strings.Contains(text, `"content":"streamed!"`) {
		t.Errorf("esperava fragmento 'streamed!':\n%s", text)
	}
	if !strings.Contains(text, `"finish_reason":"stop"`) {
		t.Error("esperava finish_reason stop")
	}
	if n := strings.Count(text, "data: [DONE]"); n != 1 {
		t.Errorf("esperava 1 [DONE], got %d:\n%s", n, text)
	}
	// usage nos logs (proxy injeta include_usage; tradutor emite chunk de usage)
	out := buf.String()
	for _, want := range []string{`"prompt_tokens":7`, `"completion_tokens":9`, `"streaming":true`} {
		if !strings.Contains(out, want) {
			t.Errorf("log nao contem %s\nlog: %s", want, out)
		}
	}
}

// TestAnthropicModelsE2E: GET /v1/models via proxy Anthropic.
func TestAnthropicModelsE2E(t *testing.T) {
	up := newAnthropicUpstream(t)
	ts, _ := newAnthropicProxy(t, up.URL)

	resp, err := http.Get(ts.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, corpo = %s", resp.StatusCode, body)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("json: %v", err)
	}
	data := got["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("data len = %d", len(data))
	}
	m0 := data[0].(map[string]any)
	if m0["id"] != "claude-3-5-sonnet" || m0["owned_by"] != "anthropic" {
		t.Errorf("model = %v", m0)
	}
}
