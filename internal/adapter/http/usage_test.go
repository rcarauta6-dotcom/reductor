package http

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestParseUsage(t *testing.T) {
	u := parseUsage([]byte(`{"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
	if u.Prompt != 10 || u.Completion != 5 || u.Total != 15 {
		t.Fatalf("parseUsage = %+v", u)
	}
	if z := parseUsage([]byte(`{"choices":[]}`)); z != (UsoTokens{}) {
		t.Fatalf("parseUsage sem usage = %+v", z)
	}
}

func TestWithUsageFlag(t *testing.T) {
	out := withUsageFlag([]byte(`{"model":"m","stream":true}`))
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	so, ok := m["stream_options"].(map[string]any)
	if !ok || so["include_usage"] != true {
		t.Fatalf("include_usage nao injetado: %s", out)
	}
	orig := []byte(`{"model":"m","stream_options":{"include_usage":true}}`)
	if got := withUsageFlag(orig); !bytes.Equal(got, orig) {
		t.Fatalf("corpo ja presente foi modificado: %s", got)
	}
	out2 := withUsageFlag([]byte(`{"model":"m","stream_options":{"bar":1}}`))
	var m2 map[string]any
	if err := json.Unmarshal(out2, &m2); err != nil {
		t.Fatal(err)
	}
	so2 := m2["stream_options"].(map[string]any)
	if so2["include_usage"] != true || so2["bar"] != float64(1) {
		t.Fatalf("stream_options mal mesclado: %s", out2)
	}
}
