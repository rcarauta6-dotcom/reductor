package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestDetectActiveModel confere a leitura do model ativo do config do OpenCode.
func TestDetectActiveModel(t *testing.T) {
	dir := t.TempDir()

	with := func(content string) string {
		p := filepath.Join(dir, "opencode.json")
		_ = os.WriteFile(p, []byte(content), 0o600)
		return detectActiveModel(p)
	}

	if got := with(`{"model":"anthropic:claude-sonnet"}`); got != "anthropic:claude-sonnet" {
		t.Errorf("model válido: esperado %q, got %q", "anthropic:claude-sonnet", got)
	}
	if got := with(`{"provider":{}}`); got != "" {
		t.Errorf("sem chave 'model': esperado '', got %q", got)
	}
	if got := with(`{"model": 42}`); got != "" {
		t.Errorf("model não-string: esperado '', got %q", got)
	}
	if got := with(`{invalido`); got != "" {
		t.Errorf("JSON inválido: esperado '', got %q", got)
	}
	if got := detectActiveModel(filepath.Join(dir, "nao-existe.json")); got != "" {
		t.Errorf("arquivo inexistente: esperado '', got %q", got)
	}
}

// TestReadConfiguredAt confere a recuperação do configured_at de um status salvo.
func TestReadConfiguredAt(t *testing.T) {
	dir := t.TempDir()

	p := filepath.Join(dir, "status.json")
	if got := readConfiguredAt(p); got != "" {
		t.Errorf("arquivo inexistente: esperado '', got %q", got)
	}
	_ = os.WriteFile(p, []byte(`{invalido`), 0o600)
	if got := readConfiguredAt(p); got != "" {
		t.Errorf("JSON inválido: esperado '', got %q", got)
	}
	rec := StatusRecord{ConfiguredAt: "2026-01-01T00:00:00Z"}
	b, _ := json.Marshal(rec)
	_ = os.WriteFile(p, b, 0o644)
	if got := readConfiguredAt(p); got != "2026-01-01T00:00:00Z" {
		t.Errorf("expected configured_at, got %q", got)
	}
}

// TestSaveStatus confere: define configured_at na primeira integração, e
// preserva em saves subsequentes.
func TestSaveStatus(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "status.json")

	// Primeira integração: ConfiguredAt vazio -> deve ser definido.
	saveStatus(p, StatusRecord{Integrated: true, Provider: "openai"})
	var s1 StatusRecord
	data, _ := os.ReadFile(p)
	_ = json.Unmarshal(data, &s1)
	if s1.ConfiguredAt == "" {
		t.Errorf("primeiro save deveria definir configured_at")
	}
	if !s1.Integrated || s1.Provider != "openai" {
		t.Errorf("perdeu campos no round-trip: %+v", s1)
	}

	// Segundo save com configured_at já preenchido -> deve ser preservado.
	prev := s1.ConfiguredAt
	s1.Integrated = false
	s1.Provider = "anthropic"
	saveStatus(p, s1)
	var s2 StatusRecord
	data, _ = os.ReadFile(p)
	_ = json.Unmarshal(data, &s2)
	if s2.ConfiguredAt != prev {
		t.Errorf("configured_at deveria ser preservado (%q -> %q)", prev, s2.ConfiguredAt)
	}
	if s2.Provider != "anthropic" {
		t.Errorf("provedor não atualizado: got %q", s2.Provider)
	}
}

// TestBoolStr é trivial, mas fecha as duas saídas do helper.
func TestBoolStr(t *testing.T) {
	if boolStr(true) != "rodando" {
		t.Errorf("boolStr(true) esperado 'rodando'")
	}
	if boolStr(false) != "parado" {
		t.Errorf("boolStr(false) esperado 'parado'")
	}
}
