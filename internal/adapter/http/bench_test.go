package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"contextgraph/internal/adapter/llm"
	"contextgraph/internal/adapter/llm/testprovider"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
	"contextgraph/internal/logging"
)

// TestP95PassThrough mede P95 < 50 ms em pass-through (decisão D-09).
func TestP95PassThrough(t *testing.T) {
	stub := testprovider.New()
	defer stub.Close()
	log := logging.New("error")
	ic := &core.InterceptorRequisicao{
		Cfg:       &config.Config{Provider: "openai", BaseURL: stub.URL + "/v1", Listen: config.DefaultListen},
		Providers: map[string]core.Provider{"openai": llm.NewOpenAI("openai", stub.URL+"/v1", "", 5*time.Second, 10*time.Minute)},
		Pipeline:  core.NoopPipeline{},
		Log:       log,
	}
	ts := httptest.NewServer(New(ic, log, "test").Handler())
	defer ts.Close()

	samples := make([]time.Duration, 0, 200)
	body := []byte(`{"model":"m","messages":[{"role":"user","content":"oi"}]}`)
	for i := 0; i < 200; i++ {
		start := time.Now()
		resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		samples = append(samples, time.Since(start))
	}
	sort.Slice(samples, func(a, b int) bool { return samples[a] < samples[b] })
	p95 := samples[int(float64(len(samples))*0.95)]
	if p95 > 50*time.Millisecond {
		t.Errorf("P95 = %v, esperado < 50ms", p95)
	}
	t.Logf("P95 pass-through: %v", p95)
}
