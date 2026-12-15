package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// setIgual compara dois []string como conjuntos (as names vêm de map, ordem
// não é garantida).
func setIgual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, y := range b {
		if !m[y] {
			return false
		}
	}
	return true
}

// TestExtractProviderNames cobre os ramos do parser: provider válido, ausente,
// JSON inválido e provider não-mapa.
func TestExtractProviderNames(t *testing.T) {
	cases := []struct {
		name  string
		data  string
		want  []string
		wantN bool // se false, espera nil
	}{
		{"valido", `{"provider":{"openai":{},"anthropic":{},"local":{}}}`, []string{"openai", "anthropic", "local"}, true},
		{"sem-provider", `{"model":"x"}`, nil, false},
		{"json-invalido", `{nao`, nil, false},
		{"provider-nao-mapa", `{"provider":"openai"}`, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractProviderNames([]byte(tc.data))
			if !tc.wantN {
				if got != nil {
					t.Fatalf("esperava nil, got %v", got)
				}
				return
			}
			if !setIgual(got, tc.want) {
				t.Errorf("esperava conjunto %v, got %v", tc.want, got)
			}
		})
	}
}

// TestCheckHealth confere a heurística de healthz: 200+corpo com "ok" -> true;
// status errado, corpo errado ou proxy fora do ar -> false.
func TestCheckHealth(t *testing.T) {
	// Proxy "saudável": 200 e corpo "ok".
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	}))
	defer healthy.Close()
	if !checkHealth(healthy.Listener.Addr().String()) {
		t.Errorf("proxy saudável deveria responder true")
	}

	// Corpo não contém "ok".
	weirdBody := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("sem a palavra certa"))
	}))
	defer weirdBody.Close()
	if checkHealth(weirdBody.Listener.Addr().String()) {
		t.Errorf("corpo sem 'ok' deveria retornar false")
	}

	// Status != 200.
	boom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "ok", http.StatusServiceUnavailable) // 503, corpo tem "ok"
	}))
	defer boom.Close()
	if checkHealth(boom.Listener.Addr().String()) {
		t.Errorf("status 503 deveria retornar false mesmo com 'ok' no corpo")
	}

	// Porta fechada -> false.
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	dead := closed.Listener.Addr().String()
	closed.Close()
	if checkHealth(dead) {
		t.Errorf("proxy fora do ar deveria retornar false")
	}
}
