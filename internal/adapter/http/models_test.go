package http

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"contextgraph/internal/config"
	"contextgraph/internal/core"
	"contextgraph/internal/adapter/llm"
)

func newModelsServer(upstreamURL string) *Server {
	cfg := config.Default()
	cfg.Provider = "openai"
	cfg.BaseURL = upstreamURL
	cfg.Listen = "127.0.0.1:0"
	providers := map[string]core.Provider{
		"openai": llm.NewOpenAI("openai", upstreamURL, "test-key", 0, 0),
	}
	ic := &core.InterceptorRequisicao{Cfg: cfg, Providers: providers, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return New(ic, slog.New(slog.NewTextHandler(io.Discard, nil)), "dev")
}

func TestModelsEndpointProxied(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path inesperado: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"gpt-4o","object":"model","created":0,"owned_by":"openai"}]}`))
	}))
	defer up.Close()

	srv := newModelsServer(up.URL + "/v1")
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, corpo = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body["object"] != "list" {
		t.Errorf("object = %v", body["object"])
	}
	data := body["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("data len = %d", len(data))
	}
	m0 := data[0].(map[string]any)
	if m0["id"] != "gpt-4o" || m0["object"] != "model" {
		t.Errorf("model = %v", m0)
	}
	if !strings.Contains(rec.Body.String(), "gpt-4o") {
		t.Errorf("corpo não contém gpt-4o: %s", rec.Body.String())
	}
}

func TestModelsEndpointFallbackEmpty(t *testing.T) {
	// Upstream que devolve 404 em /models: deve cair na lista vazia compatível.
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"message":"not found"}}`))
	}))
	defer up.Close()

	srv := newModelsServer(up.URL + "/v1")
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (esperava fallback 200), corpo = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body["object"] != "list" {
		t.Errorf("object = %v", body["object"])
	}
	if data, _ := body["data"].([]any); len(data) != 0 {
		t.Errorf("data deveria ser vazio, got %v", data)
	}
}
