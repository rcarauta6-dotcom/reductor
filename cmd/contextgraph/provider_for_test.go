package main

import (
	"testing"

	"contextgraph/internal/adapter/llm"
	"contextgraph/internal/config"
	"contextgraph/internal/core"
)

// cfgPara monta uma config válida com o provedor (e a chave) desejados.
func cfgPara(provider string) *config.Config {
	c := config.Default()
	c.Provider = provider
	c.Keys = map[string][]string{provider: {"chave-" + provider}}
	return c
}

// TestProviderFor confere a decisão D-04: cada provider vira o adaptador
// correto (anthropic/local caem no específico; demais no OpenAI-compatível).
func TestProviderFor(t *testing.T) {
	tests := []struct {
		prov  string
		check func(core.Provider) bool
		what  string
	}{
		{"anthropic", func(p core.Provider) bool { _, ok := p.(*llm.Anthropic); return ok }, "*llm.Anthropic"},
		{"local", func(p core.Provider) bool { _, ok := p.(*llm.Local); return ok }, "*llm.Local"},
		{"openai", func(p core.Provider) bool { _, ok := p.(*llm.OpenAI); return ok }, "*llm.OpenAI (default)"},
		{"groq", func(p core.Provider) bool { _, ok := p.(*llm.OpenAI); return ok }, "*llm.OpenAI (outro)"},
	}
	for _, tc := range tests {
		t.Run(tc.prov, func(t *testing.T) {
			p := providerFor(cfgPara(tc.prov))
			if p == nil {
				t.Fatalf("providerFor(%q) retornou nil", tc.prov)
			}
			if !tc.check(p) {
				t.Errorf("providerFor(%q) deveria devolver %s", tc.prov, tc.what)
			}
		})
	}
}
