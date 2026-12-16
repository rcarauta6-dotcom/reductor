package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"contextgraph/internal/config"
)

// fakeProvider é um provedor mínimo sem ListModels (cobre o fallback).
type fakeProvider struct{ name string }

func (f fakeProvider) Name() string { return f.name }
func (f fakeProvider) Invoke(_ context.Context, _ []byte) ([]byte, int, error) {
	return []byte(`{"ok":true}`), 200, nil
}
func (f fakeProvider) InvokeStream(_ context.Context, _ []byte, sink func([]byte)) error {
	sink([]byte("data: {}\n"))
	return nil
}

// fakeProviderLM implementa ListModels com corpo/status controláveis.
type fakeProviderLM struct {
	body   []byte
	status int
	err    error
}

func (f fakeProviderLM) Name() string { return "lm" }
func (f fakeProviderLM) Invoke(_ context.Context, _ []byte) ([]byte, int, error) {
	return []byte(`{"ok":true}`), 200, nil
}
func (f fakeProviderLM) InvokeStream(_ context.Context, _ []byte, _ func([]byte)) error {
	return nil
}
func (f fakeProviderLM) ListModels(_ context.Context) ([]byte, int, error) {
	return f.body, f.status, f.err
}

// errPipeline sempre falha (testa fail-open de AplicarPipeline).
type errPipeline struct{}

func (errPipeline) Transform(_ context.Context, _ []byte) ([]byte, error) {
	return nil, errors.New("boom")
}

func newIC(p Provider) *InterceptorRequisicao {
	cfg := config.Default()
	return &InterceptorRequisicao{
		Cfg:       cfg,
		Providers: map[string]Provider{cfg.Provider: p},
		Pipeline:  NoopPipeline{},
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestValidarJSON(t *testing.T) {
	ic := newIC(fakeProvider{name: "x"})
	if err := ic.ValidarJSON([]byte(`{"model":"m"}`)); err != nil {
		t.Errorf("json válido rejeitado: %v", err)
	}
	for _, bad := range []string{`{`, `nao-json`, ``, `[1,2]`} {
		if err := ic.ValidarJSON([]byte(bad)); err == nil {
			t.Errorf("json %q deveria rejeitar", bad)
		}
	}
}

func TestModelExtraiCampo(t *testing.T) {
	if got := Model([]byte(`{"model":"gpt-4o"}`)); got != "gpt-4o" {
		t.Errorf("Model = %q", got)
	}
	if got := Model([]byte(`{}`)); got != "" {
		t.Errorf("Model vazio = %q", got)
	}
	if got := Model([]byte(`{invalido`)); got != "" {
		t.Errorf("Model json inválido = %q (esperava vazio)", got)
	}
}

func TestStreamFlag(t *testing.T) {
	if !StreamFlag([]byte(`{"stream":true}`)) {
		t.Error("stream:true deveria ser true")
	}
	if StreamFlag([]byte(`{"stream":false}`)) {
		t.Error("stream:false deveria ser false")
	}
	if StreamFlag([]byte(`{}`)) {
		t.Error("sem campo stream deveria ser false")
	}
}

func TestProvedorPara(t *testing.T) {
	p := fakeProvider{name: "x"}
	ic := newIC(p)
	got, err := ic.ProvedorPara("qualquer")
	if err != nil || got == nil || got.Name() != "x" {
		t.Errorf("ProvedorPara = %v, %v", got, err)
	}
	ic.Providers = map[string]Provider{}
	if _, err := ic.ProvedorPara(""); err == nil {
		t.Error("provedor ausente deveria dar erro")
	}
}

func TestAplicarPipelineFailOpen(t *testing.T) {
	ic := newIC(fakeProvider{name: "x"})
	raw := []byte(`{"model":"m"}`)
	if out := ic.AplicarPipeline(context.Background(), raw); !strings.EqualFold(string(out), string(raw)) && string(out) != string(raw) {
		t.Errorf("fail-open deveria devolver raw, got %s", out)
	}
	ic.Pipeline = errPipeline{}
	if out := ic.AplicarPipeline(context.Background(), raw); string(out) != string(raw) {
		t.Errorf("fail-open com erro deveria devolver raw intacto, got %s", out)
	}
	ic.Pipeline = PrunePipeline{R: config.Reduce{Enabled: false}}
	if out := ic.AplicarPipeline(context.Background(), raw); string(out) != string(raw) {
		t.Errorf("pipeline prune desligado deveria devolver raw, got %s", out)
	}
}

func TestNoopPipelineIdentidade(t *testing.T) {
	out, err := NoopPipeline{}.Transform(context.Background(), []byte("abc"))
	if err != nil || string(out) != "abc" {
		t.Errorf("Noop = %q, %v", out, err)
	}
}

func TestListModelsSemProvedor(t *testing.T) {
	ic := newIC(fakeProvider{name: "x"})
	ic.Providers = map[string]Provider{}
	body, status, err := ic.ListModels(context.Background())
	if err == nil || status != 503 || body != nil {
		t.Errorf("sem provedor = body %v status %d err %v (quer nil/503/erro)", body, status, err)
	}
}

func TestListModelsSemInterface(t *testing.T) {
	ic := newIC(fakeProvider{name: "x"})
	body, status, err := ic.ListModels(context.Background())
	if err != nil || status != 200 {
		t.Fatalf("status %d err %v", status, err)
	}
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	if m["object"] != "list" {
		t.Errorf("object = %v", m["object"])
	}
	if d, _ := m["data"].([]any); len(d) != 0 {
		t.Errorf("data = %v (quer vazio)", d)
	}
}

func TestListModelsComInterfaceOK(t *testing.T) {
	wantBody := []byte(`{"object":"list","data":[{"id":"m1"}]}`)
	ic := newIC(fakeProviderLM{body: wantBody, status: 200})
	body, status, err := ic.ListModels(context.Background())
	if err != nil || status != 200 || string(body) != string(wantBody) {
		t.Errorf("ok = %s %d %v", body, status, err)
	}
}

func TestListModelsComInterfaceErroFallback(t *testing.T) {
	ic := newIC(fakeProviderLM{err: errors.New("upstream sem /models")})
	body, status, err := ic.ListModels(context.Background())
	if err != nil || status != 200 {
		t.Fatalf("status %d err %v (quer 200/nil fallback)", status, err)
	}
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	if m["object"] != "list" {
		t.Errorf("object = %v", m["object"])
	}
}

func TestSanitizeModelList(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string // substring esperada em data[0].id ou "" p/ lista vazia
	}{
		{"valido completo", `{"object":"list","data":[{"id":"gpt-4o","object":"model","created":123,"owned_by":"openai"}]}`, "gpt-4o"},
		{"sem object", `{"data":[{"id":"m1"}]}`, "m1"},
		{"sem owned_by usa contextgraph", `{"object":"list","data":[{"id":"m2"}]}`, "m2"},
		{"id numerico vira vazio", `{"object":"list","data":[{"id":7}]}`, ""},
		{"item nao-mapa ignorado", `{"object":"list","data":["lixo",{"id":"bom"}]}`, "bom"},
		{"json invalido vira vazio", `{nao`, ""},
		{"data nula vira vazio", `{"object":"list","data":null}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := SanitizeModelList([]byte(tc.in))
			var m struct {
				Object string `json:"object"`
				Data   []struct {
					ID      string `json:"id"`
					Object  string `json:"object"`
					OwnedBy string `json:"owned_by"`
					Created int64  `json:"created"`
				} `json:"data"`
			}
			if err := json.Unmarshal(out, &m); err != nil {
				t.Fatalf("saída inválida %s: %v", out, err)
			}
			if m.Object != "list" {
				t.Errorf("object = %q", m.Object)
			}
			if tc.want == "" {
				// ou lista vazia, ou todos ids vazios (caso item-numero)
				for _, d := range m.Data {
					if d.ID != "" {
						t.Errorf("esperava ids vazios/lista vazia, got %+v", m.Data)
					}
				}
				return
			}
			found := false
			for _, d := range m.Data {
				if d.ID == tc.want {
					found = true
					if d.Object != "model" {
						t.Errorf("object do modelo = %q", d.Object)
					}
					if d.OwnedBy == "" {
						t.Error("owned_by vazio")
					}
				}
			}
			if !found {
				t.Errorf("id %q não encontrado em %s", tc.want, out)
			}
		})
	}
}

func TestSanitizeModelListDefaults(t *testing.T) {
	out := SanitizeModelList([]byte(`{"data":[{"created":99}]}`))
	var m struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.Unmarshal(out, &m)
	if len(m.Data) != 1 || m.Data[0]["created"] != float64(99) || m.Data[0]["owned_by"] != "contextgraph" || m.Data[0]["id"] != "" {
		t.Errorf("defaults errados: %+v", m.Data)
	}
}

func TestNewPipeline(t *testing.T) {
	if _, ok := NewPipeline(nil).(NoopPipeline); !ok {
		t.Error("nil cfg deveria ser Noop")
	}
	cfg := config.Default()
	if _, ok := NewPipeline(cfg).(NoopPipeline); !ok {
		t.Error("reduce desligado deveria ser Noop")
	}
	cfg.Reduce.Enabled = true
	if _, ok := NewPipeline(cfg).(PrunePipeline); !ok {
		t.Error("reduce ligado deveria ser PrunePipeline")
	}
}

func TestPrunePipelineTransform(t *testing.T) {
	p := PrunePipeline{R: config.Reduce{Enabled: false}}
	out, err := p.Transform(context.Background(), []byte(`{"model":"m"}`))
	if err != nil || string(out) != `{"model":"m"}` {
		t.Errorf("Transform desligado = %s, %v", out, err)
	}
}
