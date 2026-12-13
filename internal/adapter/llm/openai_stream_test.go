package llm

import (
	"bytes"
	"context"
	"testing"

	"contextgraph/internal/adapter/llm/testprovider"
)

// TestInvokeStreamPreservesSSEFraming trava o bug em que o adaptador
// OpenAI descartava linhas vazias, quebrando os delimitadores de evento SSE.
func TestInvokeStreamPreservesSSEFraming(t *testing.T) {
	stub := testprovider.New()
	defer stub.Close()
	p := NewOpenAI("stub", stub.URL+"/v1", "", 0, 0)

	var out bytes.Buffer
	n := 0
	err := p.InvokeStream(context.Background(), []byte(`{"stream":true}`), func(ev []byte) {
		out.Write(ev)
		n++
	})
	if err != nil {
		t.Fatalf("InvokeStream: %v", err)
	}

	want := "data: {\"id\":\"c1\"}\n\ndata: {\"id\":\"c2\"}\n"
	if got := out.String(); got != want {
		t.Fatalf("framing SSE corrompido:\n got  %q\n want %q", got, want)
	}
	// 3 eventos de linha: data, linha vazia (delimitador), data.
	if n != 3 {
		t.Fatalf("chunks = %d, esperado 3", n)
	}
}
