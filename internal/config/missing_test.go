package config

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadErros(t *testing.T) {
	// arquivo inexistente -> erro com dica do init
	if _, err := Load(filepath.Join(t.TempDir(), "nao-existe.yaml")); err == nil {
		t.Error("arquivo ausente deveria dar erro")
	}
	// YAML inválido -> erro
	p := writeTempYAML(t, "provider: [quebrado")
	if _, err := Load(p); err == nil {
		t.Error("YAML inválido deveria dar erro")
	}
	// pasta como caminho: ReadFile falha (não é NotExist) -> erro de leitura
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("diretório como config deveria dar erro")
	}
}

func TestValidateRamos(t *testing.T) {
	// provider vazio
	c := Default()
	c.Provider = ""
	if err := c.Validate(); err == nil {
		t.Error("provider vazio deveria rejeitar")
	}
	// base_url vazia
	c = Default()
	c.BaseURL = ""
	if err := c.Validate(); err == nil {
		t.Error("base_url vazia deveria rejeitar")
	}
	// listen vazio -> default preenchido
	c = Default()
	c.Listen = ""
	if err := c.Validate(); err != nil {
		t.Fatalf("listen vazio deveria preencher default: %v", err)
	}
	if c.Listen != DefaultListen {
		t.Errorf("listen = %q", c.Listen)
	}
	// base_url sem host -> erro de checkSelfLoop. "v1" vira "http://v1"
	// (host "v1" válido p/ url.Parse), então usa "?q" (host vazio).
	c = Default()
	c.BaseURL = "?q"
	if err := c.Validate(); err == nil {
		t.Error("base_url sem host deveria rejeitar")
	}
	// URL malformada -> erro de parse.
	c = Default()
	c.BaseURL = "http://[::1"
	if err := c.Validate(); err == nil {
		t.Error("base_url malformada deveria rejeitar")
	}
	// self-loop detectado via Validate
	c = Default()
	c.BaseURL = "http://127.0.0.1:8080/v1"
	if err := c.Validate(); err == nil {
		t.Error("self-loop deveria rejeitar")
	}
	// timeout negativo -> erro
	c = Default()
	c.TimeoutNonStream = "-1s"
	if err := c.Validate(); err == nil {
		t.Error("timeout negativo deveria rejeitar")
	}
}

func TestParseTimeoutDireto(t *testing.T) {
	if d, err := parseTimeout("", 7); err != nil || d != 7 {
		t.Errorf("vazio = %v %v (quer default 7ns)", d, err)
	}
	if d, err := parseTimeout("2s", 7); err != nil || d.String() != "2s" {
		t.Errorf("2s = %v %v", d, err)
	}
	if _, err := parseTimeout("banana", 7); err == nil {
		t.Error("inválido deveria dar erro")
	}
	if _, err := parseTimeout("0s", 7); err == nil {
		t.Error("zero deveria dar erro")
	}
	if _, err := parseTimeout("-5s", 7); err == nil {
		t.Error("negativo deveria dar erro")
	}
}

func TestApplyEnvRamos(t *testing.T) {
	// inválidos ignorados (percent/threshold/keeprecent/recency ruins)
	t.Setenv("CG_REDUCE_PERCENT", "nao-numero")
	t.Setenv("CG_REDUCE_THRESHOLD", "x")
	t.Setenv("CG_REDUCE_KEEPRECENT", "y")
	t.Setenv("CG_REDUCE_RECENCY", "z")
	t.Setenv("CG_REDUCE_ENABLE", "false")
	cfg := Default()
	cfg.applyEnv()
	if cfg.Reduce.Percent != Default().Reduce.Percent {
		t.Errorf("percent inválido alterou: %d", cfg.Reduce.Percent)
	}
	if cfg.Reduce.Enabled {
		t.Error("enable false deveria ser false")
	}
	// válidos restantes
	t.Setenv("CG_REDUCE_THRESHOLD", "500")
	t.Setenv("CG_REDUCE_KEEPRECENT", "4")
	t.Setenv("CG_REDUCE_RECENCY", "0.25")
	t.Setenv("CG_REDUCE_ENABLE", "1")
	cfg.applyEnv()
	if !cfg.Reduce.Enabled || cfg.Reduce.ThresholdTokens != 500 || cfg.Reduce.KeepRecent != 4 || cfg.Reduce.Recency != 0.25 {
		t.Errorf("reduce env = %+v", cfg.Reduce)
	}
	// CG_<PROVIDOR>_API_KEY extra (lowercase do nome)
	t.Setenv("CG_OMNIROUTE_API_KEY", "chave-omni")
	cfg.applyEnv()
	if got := cfg.KeyFor("omniroute"); got != "chave-omni" {
		t.Errorf("CG_OMNIROUTE_API_KEY = %q", got)
	}
}

func TestNormalizeReduceExtremos(t *testing.T) {
	cfg := Default()
	cfg.Reduce = Reduce{Percent: -10, Recency: -1, Mode: "TRUNC"}
	_ = cfg.Validate()
	if cfg.Reduce.Percent != 0 {
		t.Errorf("percent negativo = %d, quer 0", cfg.Reduce.Percent)
	}
	if cfg.Reduce.Recency != 0 {
		t.Errorf("recency negativa = %v, quer 0", cfg.Reduce.Recency)
	}
	if cfg.Reduce.Mode != "smart" {
		t.Errorf("mode TRUNC maiúsculo deveria normalizar p/ smart (só trunc minúsculo é aceito), got %q", cfg.Reduce.Mode)
	}
	cfg = Default()
	cfg.Reduce.Recency = math.NaN()
	_ = cfg.Validate()
	if cfg.Reduce.Recency != 0 {
		t.Errorf("NaN deveria virar 0, got %v", cfg.Reduce.Recency)
	}
	cfg = Default()
	cfg.Reduce.Mode = "trunc"
	_ = cfg.Validate()
	if cfg.Reduce.Mode != "trunc" {
		t.Errorf("trunc deveria preservar, got %q", cfg.Reduce.Mode)
	}
}

func TestAppendKeyNilMap(t *testing.T) {
	cfg := &Config{} // Keys nil
	cfg.appendKey("openai", "k1")
	cfg.appendKey("openai", "k2")
	if cfg.NumKeys("openai") != 2 || cfg.KeyFor("openai") != "k2" {
		t.Errorf("appendKey com map nil = %+v", cfg.Keys)
	}
}

func TestToYAMLRoundTripEPermissoes(t *testing.T) {
	out := Default().ToYAML()
	if len(out) == 0 || !strings.Contains(string(out), "provider") {
		t.Errorf("ToYAML vazio/sem provider: %s", out)
	}
	// Load a partir do YAML gerado deve validar
	p := filepath.Join(t.TempDir(), "gen.yaml")
	if err := os.WriteFile(p, out, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load do YAML gerado: %v", err)
	}
	if cfg.Provider == "" || cfg.BaseURL == "" {
		t.Errorf("round-trip incompleto: %+v", cfg)
	}
}
