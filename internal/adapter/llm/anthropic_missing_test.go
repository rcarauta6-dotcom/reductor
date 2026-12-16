package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtractMaxTokens(t *testing.T) {
	cases := []struct {
		name string
		m    map[string]any
		want int
	}{
		{"max_tokens float", map[string]any{"max_tokens": float64(123)}, 123},
		{"max_tokens int", map[string]any{"max_tokens": 77}, 77},
		{"max_completion float", map[string]any{"max_completion_tokens": float64(55)}, 55},
		{"max_completion int", map[string]any{"max_completion_tokens": 44}, 44},
		{"zero cai p/ completion", map[string]any{"max_tokens": float64(0), "max_completion_tokens": 9}, 9},
		{"negativo cai p/ default", map[string]any{"max_tokens": float64(-3)}, defaultMaxTokens},
		{"string cai p/ default", map[string]any{"max_tokens": "100"}, defaultMaxTokens},
		{"ausente default", map[string]any{}, defaultMaxTokens},
	}
	for _, tc := range cases {
		if got := extractMaxTokens(tc.m); got != tc.want {
			t.Errorf("%s: got %d quer %d", tc.name, got, tc.want)
		}
	}
}

func TestNormalizeStop(t *testing.T) {
	if got := normalizeStop("fim"); len(got) != 1 || got[0] != "fim" {
		t.Errorf("string: %v", got)
	}
	if got := normalizeStop(""); got != nil {
		t.Errorf("vazia: %v (quer nil)", got)
	}
	if got := normalizeStop([]any{"a", "", 3, "b"}); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("[]any: %v", got)
	}
	if got := normalizeStop([]string{"x", "", "y"}); len(got) != 2 {
		t.Errorf("[]string: %v", got)
	}
	if got := normalizeStop(42); got != nil {
		t.Errorf("tipo errado: %v (quer nil)", got)
	}
	if got := normalizeStop(nil); got != nil {
		t.Errorf("nil: %v", got)
	}
}

func TestExtractTextTipos(t *testing.T) {
	if got := extractText(nil); got != "" {
		t.Errorf("nil = %q", got)
	}
	if got := extractText("oi"); got != "oi" {
		t.Errorf("string = %q", got)
	}
	arr := []any{
		map[string]any{"type": "text", "text": "a"},
		map[string]any{"type": "image", "text": "ignora"},
		map[string]any{"type": "text", "text": "b"},
		"lixo",
	}
	if got := extractText(arr); got != "a\nb" {
		t.Errorf("multipart = %q", got)
	}
	if got := extractText(42); got != "42" {
		t.Errorf("número = %q", got)
	}
}

func TestMergeContent(t *testing.T) {
	cases := []struct {
		name string
		a, b any
	}{
		{"strings", "ola", "mundo"},
		{"string vazia a", "", "mundo"},
		{"string vazia b", "ola", ""},
		{"ambos vazia", "", ""},
		{"blocos", []map[string]any{{"type": "text", "text": "a"}}, []map[string]any{{"type": "text", "text": "b"}}},
		{"string+blocos", "a", []map[string]any{{"type": "text", "text": "b"}}},
		{"blocos+string", []map[string]any{{"type": "text", "text": "a"}}, "b"},
		{"nil+string", nil, "b"},
		{"string+nil", "a", nil},
	}
	for _, tc := range cases {
		out := mergeContent(tc.a, tc.b)
		if out == nil && tc.a != nil && tc.b != nil {
			t.Errorf("%s: nil inesperado", tc.name)
		}
	}
	if got := mergeContent("ola", "mundo"); got != "ola\nmundo" {
		t.Errorf("strings = %v", got)
	}
	if got := mergeContent("", "mundo"); got != "mundo" {
		t.Errorf("vazia a = %v", got)
	}
}

func TestTranslateRequestErros(t *testing.T) {
	if _, err := translateOpenAIToAnthropic([]byte(`{quebrado`)); err == nil {
		t.Error("json quebrado deveria dar erro")
	}
	if _, err := translateOpenAIToAnthropic([]byte(`null`)); err == nil {
		t.Error("null deveria dar erro (requisição vazia)")
	}
	if _, err := translateOpenAIToAnthropic([]byte(`{"messages":[]}`)); err == nil {
		t.Error("sem model deveria dar erro")
	}
}

func TestTranslateRequestCamposExtras(t *testing.T) {
	raw := `{"model":"m","temperature":0.5,"top_p":0.9,"stream":true,"n":3,"presence_penalty":1,"seed":7,"messages":[{"role":"user","content":"oi"}]}`
	out, err := translateOpenAIToAnthropic([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	for _, drop := range []string{"n", "presence_penalty", "seed"} {
		if _, ok := m[drop]; ok {
			t.Errorf("campo não suportado %q deveria ser removido: %s", drop, out)
		}
	}
	if m["temperature"] != 0.5 || m["top_p"] != 0.9 || m["stream"] != true {
		t.Errorf("campos válidos perdidos: %s", out)
	}
	if m["max_tokens"] == nil {
		t.Errorf("max_tokens ausente: %s", out)
	}
}

func TestConvertToolsRamos(t *testing.T) {
	tools := []any{
		map[string]any{"type": "function", "function": map[string]any{"name": "f1", "description": "d", "parameters": map[string]any{"type": "object"}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "f2"}},
		map[string]any{"type": "outro", "function": map[string]any{"name": "fx"}},
		"lixo",
	}
	out := convertTools(tools)
	if len(out) != 2 {
		t.Fatalf("tools = %v (quer 2 válidas)", out)
	}
	if out[1]["input_schema"] == nil {
		t.Error("sem parameters deveria ganhar schema default")
	}
	if got := convertTools(nil); got != nil {
		t.Errorf("nil = %v", got)
	}
}

func TestConvertToolChoiceRamos(t *testing.T) {
	if got := convertToolChoice("auto"); got == nil {
		t.Error("auto nil")
	}
	if got := convertToolChoice("none"); got != nil {
		t.Errorf("none = %v (quer nil/omitido)", got)
	}
	if got := convertToolChoice("required"); got == nil {
		t.Error("required nil")
	}
	fn := convertToolChoice(map[string]any{"type": "function", "function": map[string]any{"name": "minha"}})
	if fn == nil {
		t.Error("function choice nil")
	}
	if got := convertToolChoice(123); got != nil {
		t.Errorf("tipo errado = %v", got)
	}
}

func TestTranslateErrorsEFallbacks(t *testing.T) {
	// json inválido em translateAnthropicToOpenAI -> erro
	if _, err := translateAnthropicToOpenAI([]byte(`{quebrado`)); err == nil {
		t.Error("json quebrado deveria dar erro")
	}
	// corpo de erro Anthropic -> vira erro OpenAI (sem erro Go)
	out, err := translateAnthropicToOpenAI([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"tente depois"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "overloaded_error") || !strings.Contains(string(out), "tente depois") {
		t.Errorf("erro traduzido = %s", out)
	}
	// translateAnthropicError com json válido e inválido
	if got := translateAnthropicError([]byte(`{"type":"error","error":{"type":"x","message":"y"}}`)); !strings.Contains(string(got), `"y"`) {
		t.Errorf("erro válido = %s", got)
	}
	if got := translateAnthropicError([]byte(`lixo`)); !strings.Contains(string(got), "api_error") {
		t.Errorf("erro inválido = %s", got)
	}
	// mapFinishReason completo
	for reason, want := range map[string]string{
		"end_turn": "stop", "max_tokens": "length", "stop_sequence": "stop",
		"tool_use": "tool_calls", "desconhecido": "stop", "": "stop",
	} {
		if got := mapFinishReason(reason); got != want {
			t.Errorf("mapFinishReason(%q) = %q quer %q", reason, got, want)
		}
	}
}

func TestToStringToInt(t *testing.T) {
	if toString(nil) != "" || toString("s") != "s" || toString(7) != "7" {
		t.Error("toString falhou")
	}
	if toInt(float64(3.9)) != 3 || toInt(5) != 5 || toInt("x") != 0 || toInt(nil) != 0 {
		t.Error("toInt falhou")
	}
}

func TestStreamConverterToolUse(t *testing.T) {
	var buf bytes.Buffer
	c := newAnthropicStreamConverter(func(b []byte) { buf.Write(b) }, false)
	c.Feed("")
	c.Feed("event: message_start")
	c.Feed(`data: {"type":"message_start","message":{"id":"m1","model":"claude","usage":{"input_tokens":10}}}`)
	c.Feed(`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"t1","name":"busca"}}`)
	c.Feed(`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}`)
	c.Feed(`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"x\"}"}}`)
	c.Feed(`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}`)
	c.Feed(`data: {"type":"message_stop"}`)
	out := buf.String()
	for _, want := range []string{`"tool_calls"`, `call_t1`, `busca`, `[DONE]`, `"tool_calls"`} {
		if !strings.Contains(out, want) {
			t.Errorf("stream sem %q:\n%s", want, out)
		}
	}
	// sem usage pedido: sem chunk de usage
	if c.includeUsage {
		t.Error("includeUsage deveria ser false")
	}
}

func TestStreamConverterUsageEDone(t *testing.T) {
	var buf bytes.Buffer
	c := newAnthropicStreamConverter(func(b []byte) { buf.Write(b) }, true)
	c.Feed(`data: {"type":"message_start","message":{"id":"m2","model":"claude","usage":{"input_tokens":12}}}`)
	c.Feed(`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"oi"}}`)
	c.Feed(`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`)
	c.Feed(`data: {"type":"message_stop"}`)
	// duplicado: finish() é idempotente (finished)
	c.Feed(`data: {"type":"message_stop"}`)
	out := buf.String()
	for _, want := range []string{`"prompt_tokens":12`, `"completion_tokens":3`, `[DONE]`, `"stop"`} {
		if !strings.Contains(out, want) {
			t.Errorf("stream sem %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "[DONE]"); n != 1 {
		t.Errorf("[DONE] x%d (quer 1 só)", n)
	}
	// invocado de novo via Close não duplica
	c.Close()
	if n := strings.Count(buf.String(), "[DONE]"); n != 1 {
		t.Errorf("Close duplicou [DONE]: x%d", n)
	}
}

func TestStreamConverterErrosERamos(t *testing.T) {
	var buf bytes.Buffer
	c := newAnthropicStreamConverter(func(b []byte) { buf.Write(b) }, false)
	c.Feed(`data: {json quebrado`)
	c.Feed(`data: [DONE]`)
	c.Feed(`data: {"type":"error","error":{"type":"overloaded_error","message":"ocupado"}}`)
	if !strings.Contains(buf.String(), "overloaded_error") {
		t.Errorf("erro não emitido: %s", buf.String())
	}
	// bloco de texto (não tool) não emite tool_call
	c.Feed(`data: {"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)
	if strings.Contains(buf.String(), "tool_calls") {
		t.Errorf("bloco text não deveria emitir tool_calls: %s", buf.String())
	}
	// delta de índice sem bloco registrado: ignorado sem panic
	c.Feed(`data: {"type":"content_block_delta","index":9,"delta":{"type":"input_json_delta","partial_json":"x"}}`)
}

func TestClientWantsUsage(t *testing.T) {
	if !clientWantsUsage([]byte(`{"stream_options":{"include_usage":true}}`)) {
		t.Error("true deveria ser true")
	}
	if clientWantsUsage([]byte(`{"stream_options":{"include_usage":false}}`)) {
		t.Error("false deveria ser false")
	}
	if clientWantsUsage([]byte(`{}`)) {
		t.Error("ausente deveria ser false")
	}
	if clientWantsUsage([]byte(`{quebrado`)) {
		t.Error("inválido deveria ser false")
	}
}

func TestAnthropicInvokeErros(t *testing.T) {
	// upstream 500 com erro Anthropic -> traduz + erro Go
	up500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"api_error","message":"falhou"}}`))
	}))
	defer up500.Close()
	p := NewAnthropic("k", up500.URL, 5*time.Second, time.Minute)
	body, status, err := p.Invoke(context.Background(), []byte(`{"model":"m","messages":[]}`))
	if err == nil || status != 500 {
		t.Errorf("500 = %s %d %v", body, status, err)
	}
	if !strings.Contains(string(body), "falhou") {
		t.Errorf("corpo 500 = %s", body)
	}

	// upstream 400 -> repassa traduzido SEM erro Go
	up400 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"ruim"}}`))
	}))
	defer up400.Close()
	p2 := NewAnthropic("k", up400.URL, 5*time.Second, time.Minute)
	body, status, err = p2.Invoke(context.Background(), []byte(`{"model":"m","messages":[]}`))
	if err != nil || status != 400 {
		t.Errorf("400 = %s %d %v (quer corpo traduzido, sem erro)", body, status, err)
	}

	// transporte morto -> erro, status 0
	p3 := NewAnthropic("k", "http://127.0.0.1:1", 2*time.Second, time.Minute)
	if _, _, err := p3.Invoke(context.Background(), []byte(`{"model":"m","messages":[]}`)); err == nil {
		t.Error("sem upstream deveria dar erro")
	}
	// corpo OpenAI inválido -> fail-open (usa raw) e ainda assim tenta upstream morto -> erro
	if err := p3.InvokeStream(context.Background(), []byte(`{quebrado`), func([]byte) {}); err == nil {
		t.Error("stream sem upstream deveria dar erro")
	}
}

func TestAnthropicInvokeStreamErroHTTP(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(429)
		_, _ = w.Write([]byte("rate limited"))
	}))
	defer up.Close()
	p := NewAnthropic("k", up.URL, 5*time.Second, time.Minute)
	var got []byte
	err := p.InvokeStream(context.Background(), []byte(`{"model":"m","messages":[]}`), func(ev []byte) { got = ev })
	if err == nil {
		t.Error("429 no stream deveria dar erro")
	}
	if !strings.Contains(string(got), "rate limited") {
		t.Errorf("sink = %q", got)
	}
}

func TestAnthropicListModelsRamos(t *testing.T) {
	// sucesso com tradução id/object/owned_by (o handler aceita com/sem
	// chave porque o 2º caso roda sem APIKey contra o mesmo upstream)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-x","type":"model"}]}`))
	}))
	defer up.Close()
	p := NewAnthropic("segredo", up.URL, 5*time.Second, time.Minute)
	body, status, err := p.ListModels(context.Background())
	if err != nil || status != 200 {
		t.Fatalf("ListModels = %d %v", status, err)
	}
	if !strings.Contains(string(body), "claude-x") || !strings.Contains(string(body), `"anthropic"`) {
		t.Errorf("tradução = %s", body)
	}
	// sem client (nil -> DefaultClient) e sem chave
	p2 := &Anthropic{BaseURL: up.URL, Version: anthropicVersion}
	if _, _, err := p2.ListModels(context.Background()); err != nil {
		t.Errorf("sem client/chave: %v", err)
	}
	// com chave: header x-api-key presente (server dedicado que exige)
	upAuth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "segredo" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Error("anthropic-version ausente")
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-x","type":"model"}]}`))
	}))
	defer upAuth.Close()
	pAuth := NewAnthropic("segredo", upAuth.URL, 5*time.Second, time.Minute)
	if _, _, err := pAuth.ListModels(context.Background()); err != nil {
		t.Errorf("com chave: %v", err)
	}
	// 404 upstream -> erro com status
	up404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }))
	defer up404.Close()
	p3 := NewAnthropic("", up404.URL, 5*time.Second, time.Minute)
	if _, status, err := p3.ListModels(context.Background()); err == nil || status != 404 {
		t.Errorf("404 = %d %v", status, err)
	}
	// corpo inválido com 200 -> erro de unmarshal
	upBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{quebrado`))
	}))
	defer upBad.Close()
	p4 := NewAnthropic("", upBad.URL, 5*time.Second, time.Minute)
	if _, _, err := p4.ListModels(context.Background()); err == nil {
		t.Error("corpo inválido deveria dar erro")
	}
	// base inválida -> erro de request
	bad := NewAnthropic("", "://invalida", 5*time.Second, time.Minute)
	if _, _, err := bad.ListModels(context.Background()); err == nil {
		t.Error("base inválida deveria dar erro")
	}
}

func TestDoAnthropicRequestURL(t *testing.T) {
	var gotPath string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Header.Get("x-api-key") != "chave" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer up.Close()
	cases := []struct{ base, want string }{
		{up.URL, "/v1/messages"},
		{up.URL + "/v1", "/v1/messages"},
		{up.URL + "/v1/messages", "/v1/messages"},
		{up.URL + "/", "/v1/messages"},
	}
	for _, tc := range cases {
		resp, err := doAnthropicRequest(context.Background(), http.DefaultClient, "chave", tc.base, []byte(`{}`))
		if err != nil {
			t.Fatalf("%s: %v", tc.base, err)
		}
		_ = resp.Body.Close()
		if gotPath != tc.want {
			t.Errorf("base %s -> path %s quer %s", tc.base, gotPath, tc.want)
		}
	}
}

func TestAnthropicDoStreamLazyClient(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "data: {}\n")
	}))
	defer up.Close()
	p := &Anthropic{APIKey: "k", BaseURL: up.URL, Version: anthropicVersion}
	if p.StreamClient != nil {
		t.Fatal("esperava nil antes")
	}
	resp, err := p.doStream(context.Background(), []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if p.StreamClient == nil {
		t.Error("lazy não criou StreamClient")
	}
}

var _ = errors.New
