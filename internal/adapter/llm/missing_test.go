package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenAINameETimeouts(t *testing.T) {
	p := NewOpenAI("openai", "http://x/v1", "k", 2*time.Second, 3*time.Second)
	if p.Name() != "openai" {
		t.Errorf("Name = %q", p.Name())
	}
	if p.Client == nil || p.Client.Timeout != 2*time.Second {
		t.Errorf("Client.Timeout = %v", p.Client.Timeout)
	}
	if p.StreamClient == nil {
		t.Error("StreamClient nil")
	}
	if p.StreamTimeout != 3*time.Second {
		t.Errorf("StreamTimeout = %v", p.StreamTimeout)
	}
}

func TestLocalNameEDelega(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer up.Close()
	l := NewLocal(up.URL+"/v1", 5*time.Second, time.Minute)
	if l.Name() != "local" {
		t.Errorf("Local.Name = %q", l.Name())
	}
	if l.OpenAI == nil || l.OpenAI.Provider != "local" {
		t.Errorf("OpenAI embutido = %+v", l.OpenAI)
	}
	body, status, err := l.Invoke(context.Background(), []byte(`{}`))
	if err != nil || status != 200 || !strings.Contains(string(body), "choices") {
		t.Errorf("Local.Invoke = %s %d %v", body, status, err)
	}
	// InvokeStream herda OpenAI: com upstream JSON (sem SSE) devolve sem erro.
	err = l.InvokeStream(context.Background(), []byte(`{"stream":true}`), func([]byte) {})
	if err != nil {
		t.Errorf("Local.InvokeStream: %v", err)
	}
}

func TestOpenAIInvokeSucessoEErro500(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "falha") {
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"error":"x"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"ok"}`))
	})
	up := httptest.NewServer(mux)
	defer up.Close()
	p := NewOpenAI("openai", up.URL+"/v1", "", 5*time.Second, time.Minute)

	body, status, err := p.Invoke(context.Background(), []byte(`{}`))
	if err != nil || status != 200 || !strings.Contains(string(body), `"ok"`) {
		t.Errorf("Invoke ok = %s %d %v", body, status, err)
	}
	body, status, err = p.Invoke(context.Background(), []byte(`{"falha":1}`))
	if err == nil || status != 500 {
		t.Errorf("Invoke 500 = %s %d err %v (quer corpo+500+erro)", body, status, err)
	}
}

func TestOpenAIInvokeTransportError(t *testing.T) {
	p := NewOpenAI("openai", "http://127.0.0.1:1/v1", "", 2*time.Second, time.Minute)
	if _, _, err := p.Invoke(context.Background(), []byte(`{}`)); err == nil {
		t.Error("transporte morto deveria dar erro")
	}
	// BaseURL inválida (sem esquema): NewRequest falha antes do dial.
	p2 := NewOpenAI("openai", "://base-invalida", "", 2*time.Second, time.Minute)
	if err := p2.InvokeStream(context.Background(), []byte(`{}`), func([]byte) {}); err == nil {
		t.Error("stream com base inválida deveria dar erro")
	}
}

func TestOpenAIListModels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer segredo" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
	})
	up := httptest.NewServer(mux)
	defer up.Close()
	p := NewOpenAI("openai", up.URL+"/v1", "segredo", 5*time.Second, time.Minute)
	body, status, err := p.ListModels(context.Background())
	if err != nil || status != 200 || !strings.Contains(string(body), `"list"`) {
		t.Errorf("ListModels = %s %d %v", body, status, err)
	}

	// 404 upstream -> erro (core cai no fallback).
	up404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(404)
	}))
	defer up404.Close()
	p2 := NewOpenAI("openai", up404.URL+"/v1", "", 5*time.Second, time.Minute)
	if _, status, err := p2.ListModels(context.Background()); err == nil || status != 404 {
		t.Errorf("ListModels 404 = status %d err %v", status, err)
	}

}

func TestOpenAIListModelsSemAPIKeyESemCliente(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("auth inesperado sem chave: %q", got)
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
	}))
	defer up.Close()
	p := &OpenAI{Provider: "openai", BaseURL: up.URL + "/v1"} // Client nil -> DefaultClient
	body, status, err := p.ListModels(context.Background())
	if err != nil || status != 200 || !strings.Contains(string(body), "list") {
		t.Errorf("sem cliente/chave = %s %d %v", body, status, err)
	}
	// BaseURL malformada: erro de NewRequest.
	bad := &OpenAI{Provider: "openai", BaseURL: "://invalida"}
	if _, _, err := bad.ListModels(context.Background()); err == nil {
		t.Error("base inválida deveria dar erro em ListModels")
	}
}

func TestStreamCtx(t *testing.T) {
	ctx := context.Background()
	_, cancel := streamCtx(ctx, 0)
	cancel() // noop, não deve panicar
	_, cancel2 := streamCtx(ctx, time.Minute)
	cancel2()
}

func TestStreamClientLazy(t *testing.T) {
	p := &OpenAI{Provider: "x"}
	c := p.streamClient()
	if c == nil {
		t.Fatal("streamClient nil")
	}
	if p.StreamClient == nil {
		t.Error("lazy não gravou StreamClient")
	}
	if p.streamClient() != c {
		t.Error("streamClient deveria reusar o mesmo cliente")
	}
}

func TestOpenAIInvokeStreamErroHTTP(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("erro upstream"))
	}))
	defer up.Close()
	p := NewOpenAI("openai", up.URL+"/v1", "", 5*time.Second, time.Minute)
	var got []byte
	err := p.InvokeStream(context.Background(), []byte(`{}`), func(ev []byte) { got = ev })
	if err == nil {
		t.Error("500 no stream deveria dar erro")
	}
	if string(got) != "erro upstream" {
		t.Errorf("sink deveria receber o corpo do erro, got %q", got)
	}
}

func TestAnthropicName(t *testing.T) {
	a := NewAnthropic("k", "https://api.anthropic.com", 2*time.Second, 3*time.Second)
	if a.Name() != "anthropic" {
		t.Errorf("Anthropic.Name = %q", a.Name())
	}
	if a.Client == nil || a.Client.Timeout != 2*time.Second {
		t.Errorf("Client = %+v", a.Client)
	}
}
