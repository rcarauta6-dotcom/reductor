package http

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"contextgraph/internal/adapter/llm"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
)

// timeoutErr implementa net.Error com Timeout()=true (testa translateStatus 504).
type timeoutErr struct{}

func (timeoutErr) Error() string   { return "timeout simulado" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

// fakeProviderHTTP é provedor controlável sem subprocesso/sinal/loop.
type fakeProviderHTTP struct {
	invokeBody   []byte
	invokeStatus int
	invokeErr    error
	streamErr    error
	name         string
}

func (f fakeProviderHTTP) Name() string { return f.name }
func (f fakeProviderHTTP) Invoke(_ context.Context, _ []byte) ([]byte, int, error) {
	return f.invokeBody, f.invokeStatus, f.invokeErr
}
func (f fakeProviderHTTP) InvokeStream(_ context.Context, _ []byte, sink func([]byte)) error {
	if f.streamErr != nil {
		return f.streamErr
	}
	sink([]byte("data: {}\n\n"))
	return nil
}

func newChatServer(t *testing.T, p core.Provider) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.Provider = "openai"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := &core.InterceptorRequisicao{
		Cfg:       cfg,
		Providers: map[string]core.Provider{"openai": p},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	return New(ic, log, "test")
}

func doChat(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestTranslateStatus(t *testing.T) {
	if got := translateStatus(0, timeoutErr{}); got != http.StatusGatewayTimeout {
		t.Errorf("timeout = %d, quer 504", got)
	}
	if got := translateStatus(502, errors.New("qualquer")); got != http.StatusBadGateway {
		t.Errorf("erro comum = %d, quer 502", got)
	}
	if got := translateStatus(200, nil); got != http.StatusBadGateway {
		t.Errorf("nil = %d, quer 502", got)
	}
	var _ net.Error = timeoutErr{}
}

func TestWithRecovererPanico(t *testing.T) {
	h := WithRecoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}), func(string) {})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("pânico = %d, quer 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "EC-04") {
		t.Errorf("corpo sem EC-04: %q", rec.Body.String())
	}
	// caminho feliz: sem pânico passa direto
	ok := WithRecoverer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), func(string) {})
	rec2 := httptest.NewRecorder()
	ok.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec2.Code != http.StatusOK {
		t.Errorf("sem pânico = %d, quer 200", rec2.Code)
	}
}

func TestErrorJSONEHealthz(t *testing.T) {
	srv := newChatServer(t, fakeProviderHTTP{name: "x"})
	rec := httptest.NewRecorder()
	srv.errorJSON(rec, http.StatusTeapot, "teste")
	if rec.Code != http.StatusTeapot || !strings.Contains(rec.Body.String(), "teste") {
		t.Errorf("errorJSON = %d %q", rec.Code, rec.Body.String())
	}
	rec2 := httptest.NewRecorder()
	srv.healthz(rec2, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), `"ok"`) {
		t.Errorf("healthz = %d %q", rec2.Code, rec2.Body.String())
	}
}

func TestChatJSONInvalido(t *testing.T) {
	srv := newChatServer(t, fakeProviderHTTP{name: "openai"})
	rec := doChat(t, srv, `{invalido`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("json inválido = %d, quer 400; corpo %s", rec.Code, rec.Body.String())
	}
}

func TestChatProvedorAusente(t *testing.T) {
	cfg := config.Default()
	cfg.Provider = "inexistente"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := &core.InterceptorRequisicao{
		Cfg:       cfg,
		Providers: map[string]core.Provider{"openai": fakeProviderHTTP{name: "openai"}},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	srv := New(ic, log, "test")
	rec := doChat(t, srv, `{"model":"m"}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("sem provedor = %d, quer 503; corpo %s", rec.Code, rec.Body.String())
	}
}

func TestChatUpstreamErro(t *testing.T) {
	srv := newChatServer(t, fakeProviderHTTP{
		name:         "openai",
		invokeBody:   []byte(`{"error":"x"}`),
		invokeStatus: 500,
		invokeErr:    errors.New("upstream quebrou"),
	})
	rec := doChat(t, srv, `{"model":"m"}`)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("erro upstream = %d, quer 502; corpo %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "falha no provedor") {
		t.Errorf("corpo sem 'falha no provedor': %s", rec.Body.String())
	}
}

func TestChatTimeoutUpstream(t *testing.T) {
	srv := newChatServer(t, fakeProviderHTTP{
		name:         "openai",
		invokeBody:   nil,
		invokeStatus: 0,
		invokeErr:    timeoutErr{},
	})
	rec := doChat(t, srv, `{"model":"m"}`)
	if rec.Code != http.StatusGatewayTimeout {
		t.Errorf("timeout = %d, quer 504; corpo %s", rec.Code, rec.Body.String())
	}
}

func TestChatSucesso(t *testing.T) {
	srv := newChatServer(t, fakeProviderHTTP{
		name:         "openai",
		invokeBody:   []byte(`{"id":"x","usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`),
		invokeStatus: 200,
	})
	rec := doChat(t, srv, `{"model":"m"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; corpo %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"id":"x"`) {
		t.Errorf("corpo inesperado: %s", rec.Body.String())
	}
}

func TestModelsSemProvedor503(t *testing.T) {
	cfg := config.Default()
	cfg.Provider = "inexistente"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := &core.InterceptorRequisicao{
		Cfg:       cfg,
		Providers: map[string]core.Provider{},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	srv := New(ic, log, "test")
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("models sem provedor = %d, quer 503; corpo %s", rec.Code, rec.Body.String())
	}
}

func TestStreamErroProvedor(t *testing.T) {
	srv := newChatServer(t, fakeProviderHTTP{name: "openai", streamErr: errors.New("stream quebrou")})
	rec := doChat(t, srv, `{"model":"m","stream":true}`)
	// stream sempre responde 200 (erro só logado depois do header) ou 500 sem flusher;
	// com recorder (tem Flush) o status é 200 e o erro não quebra o teste.
	if rec.Code != http.StatusOK {
		t.Errorf("stream com erro = %d, quer 200 (header já enviado); corpo %s", rec.Code, rec.Body.String())
	}
}

func TestUsageFromSSEEventCasos(t *testing.T) {
	if _, ok := usageFromSSEEvent([]byte("event: msg")); ok {
		t.Error("linha sem data: deveria ser false")
	}
	if _, ok := usageFromSSEEvent([]byte("data:")); ok {
		t.Error("data: vazio deveria ser false")
	}
	if _, ok := usageFromSSEEvent([]byte("data: [DONE]")); ok {
		t.Error("[DONE] deveria ser false")
	}
	if _, ok := usageFromSSEEvent([]byte(`data: {"usage":`)); ok {
		t.Error("json quebrado deveria ser false")
	}
	if _, ok := usageFromSSEEvent([]byte(`data: {"id":"1"}`)); ok {
		t.Error("sem usage deveria ser false")
	}
	u, ok := usageFromSSEEvent([]byte(`data: {"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`))
	if !ok || u.Prompt != 4 || u.Completion != 2 || u.Total != 6 {
		t.Errorf("usage válido = %+v ok=%v", u, ok)
	}
}

func TestWithUsageFlagJSONInvalido(t *testing.T) {
	in := []byte(`{quebrado`)
	if out := withUsageFlag(in); string(out) != string(in) {
		t.Errorf("json inválido deveria voltar intacto, got %s", out)
	}
}

func TestServerHandlerRecovererIntegracao(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer up.Close()
	cfg := config.Default()
	cfg.Provider = "openai"
	cfg.BaseURL = up.URL + "/v1"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := &core.InterceptorRequisicao{
		Cfg:       cfg,
		Providers: map[string]core.Provider{"openai": llm.NewOpenAI("openai", up.URL+"/v1", "", 5*time.Second, time.Minute)},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	h := New(ic, log, "test").Handler()
	if h == nil {
		t.Fatal("Handler nil")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("healthz via Handler = %d", rec.Code)
	}
}
