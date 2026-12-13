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
	"time"

	"contextgraph/internal/adapter/llm"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
)

// newUsageUpstream sobe um upstream OpenAI-compatível que devolve usage
// (JSON no modo normal, chunk final no modo streaming).
func newUsageUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Stream bool `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, `data: {"id":"c1"}

data: {"id":"c2","usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}

`)
			w.(http.Flusher).Flush()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// TestStreamCapturaUsage sobe o proxy E2E e confere que o log carrega os
// tokens capturados do chunk de usage do upstream (modo streaming).
func TestStreamCapturaUsage(t *testing.T) {
	up := newUsageUpstream(t)
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ic := &core.InterceptorRequisicao{
		Cfg:       &config.Config{Provider: "openai", BaseURL: up.URL + "/v1", Listen: config.DefaultListen},
		Providers: map[string]core.Provider{"openai": llm.NewOpenAI("openai", up.URL+"/v1", "", 5*time.Second, 10*time.Minute)},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	ts := httptest.NewServer(New(ic, log, "test").Handler())
	defer ts.Close()

	req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"m","stream":true,"messages":[{"role":"user","content":"oi"}]}`))
	req.Header.Set("X-CG-Task", "t-42")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Logf("drenagem: %v", err)
	}
	resp.Body.Close()

	out := buf.String()
	for _, want := range []string{
		`"prompt_tokens":10`, `"completion_tokens":5`, `"total_tokens":15`,
		`"task":"t-42"`, `"build":"test"`, `"model":"m"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log nao contem %s\nlog: %s", want, out)
		}
	}
}

// TestChatCapturaUsage confere a captura de usage no modo nao-streaming.
func TestChatCapturaUsage(t *testing.T) {
	up := newUsageUpstream(t)
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(buf, nil))
	ic := &core.InterceptorRequisicao{
		Cfg:       &config.Config{Provider: "openai", BaseURL: up.URL + "/v1", Listen: config.DefaultListen},
		Providers: map[string]core.Provider{"openai": llm.NewOpenAI("openai", up.URL+"/v1", "", 5*time.Second, 10*time.Minute)},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	ts := httptest.NewServer(New(ic, log, "test").Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"m","messages":[{"role":"user","content":"oi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	out := buf.String()
	for _, want := range []string{`"prompt_tokens":7`, `"completion_tokens":3`, `"total_tokens":10`} {
		if !strings.Contains(out, want) {
			t.Errorf("log nao contem %s\nlog: %s", want, out)
		}
	}
}
