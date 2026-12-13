package llm

import "testing"

func TestModelsEndpoint(t *testing.T) {
	cases := []struct{ base, want string }{
		{"", "https://api.anthropic.com/v1/models"},
		{"https://api.anthropic.com", "https://api.anthropic.com/v1/models"},
		{"http://127.0.0.1:20128/v1", "http://127.0.0.1:20128/v1/models"},
		{"http://127.0.0.1:20128/v1/", "http://127.0.0.1:20128/v1/models"},
		{"http://127.0.0.1:9999", "http://127.0.0.1:9999/v1/models"},
	}
	for _, tc := range cases {
		if got := modelsEndpoint(tc.base); got != tc.want {
			t.Errorf("modelsEndpoint(%q) = %s, quer %s", tc.base, got, tc.want)
		}
	}
}
