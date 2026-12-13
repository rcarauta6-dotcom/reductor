package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempYAML(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("escrita do yaml: %v", err)
	}
	return p
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load sem caminho deve usar padrões: %v", err)
	}
	if cfg.Provider != "openai" || cfg.BaseURL != "https://api.openai.com/v1" {
		t.Errorf("padrões inesperados: %+v", cfg)
	}
	if cfg.Listen != DefaultListen {
		t.Errorf("listen padrão = %q, quer %q", cfg.Listen, DefaultListen)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load("/tmp/nao-existe-"+filepath.Base(t.Name())+".yaml"); err == nil {
		t.Fatal("arquivo ausente deve dar erro orientando 'contextgraph init'")
	}
}

func TestLoadYAMLAndValidate(t *testing.T) {
	p := writeTempYAML(t, "provider: local\nbase_url: http://127.0.0.1:11434/v1\nlisten: 127.0.0.1:8080\ntimeout_non_stream: 5s\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Provider != "local" || cfg.BaseURL != "http://127.0.0.1:11434/v1" {
		t.Errorf("campos do YAML perdidos: %+v", cfg)
	}
	if d, _ := cfg.NonStreamTimeout(); d.String() != "5s" {
		t.Errorf("timeout_non_stream = %s", d)
	}
}

func TestSelfLoopRejected(t *testing.T) {
	cases := []struct{ base, listen string }{
		{"http://127.0.0.1:8080/v1", "127.0.0.1:8080"},
		{"HTTP://127.0.0.1:8080", "127.0.0.1:8080"},
		{"127.0.0.1:8080", "127.0.0.1:8080"},
	}
	for _, c := range cases {
		cfg := Default()
		cfg.BaseURL = c.base
		cfg.Listen = c.listen
		if err := cfg.Validate(); err == nil {
			t.Errorf("base_url=%s listen=%s: self-loop não detectado", c.base, c.listen)
		}
	}
}

func TestNoSelfLoopWhenDifferent(t *testing.T) {
	cfg := Default()
	cfg.BaseURL = "http://127.0.0.1:20128/v1"
	cfg.Listen = "127.0.0.1:8080"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("portas diferentes devem validar: %v", err)
	}
}

func TestInvalidTimeout(t *testing.T) {
	cfg := Default()
	cfg.TimeoutStream = "banana"
	if err := cfg.Validate(); err == nil {
		t.Fatal("timeout inválido deve rejeitar a config")
	}
}

func TestNormalizeReduceClamps(t *testing.T) {
	cfg := Default()
	cfg.Reduce = Reduce{Percent: 120, ThresholdTokens: -5, KeepRecent: -1, Recency: 1.5, Mode: "xpto"}
	cfg.Validate() // normaliza sem erro (provider/base_url/listen válidos por padrão)
	if cfg.Reduce.Percent != 95 {
		t.Errorf("percent = %d, quer 95", cfg.Reduce.Percent)
	}
	if cfg.Reduce.ThresholdTokens != 0 {
		t.Errorf("threshold = %d, quer 0", cfg.Reduce.ThresholdTokens)
	}
	if cfg.Reduce.KeepRecent != 0 {
		t.Errorf("keep_recent = %d, quer 0", cfg.Reduce.KeepRecent)
	}
	if cfg.Reduce.Recency != 0.95 {
		t.Errorf("recency = %v, quer 0.95", cfg.Reduce.Recency)
	}
	if cfg.Reduce.Mode != "smart" {
		t.Errorf("mode inválido = %q, quer smart", cfg.Reduce.Mode)
	}
}

func TestKeyForLastWins(t *testing.T) {
	cfg := Default()
	cfg.appendKey("openai", "a")
	cfg.appendKey("openai", "b")
	if got := cfg.KeyFor("openai"); got != "b" {
		t.Errorf("KeyFor = %q, quer b (última configurada)", got)
	}
	if cfg.NumKeys("openai") != 2 {
		t.Errorf("NumKeys = %d, quer 2", cfg.NumKeys("openai"))
	}
	if cfg.KeyFor("inexistente") != "" {
		t.Error("provedor sem chave deve devolver vazio")
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("CG_PROVIDER", "omniroute")
	t.Setenv("CG_BASE_URL", "http://127.0.0.1:20128/v1")
	t.Setenv("CG_LISTEN", "127.0.0.1:9090")
	t.Setenv("CG_API_KEY", "chave-ativa")
	t.Setenv("CG_OPENAI_API_KEY", "chave-openai")
	t.Setenv("CG_REDUCE_ENABLE", "true")
	t.Setenv("CG_REDUCE_PERCENT", "70")
	t.Setenv("CG_REDUCE_RECENCY", "0.6")
	t.Setenv("CG_REDUCE_MODE", "TRUNC")

	cfg := Default()
	cfg.applyEnv()

	if cfg.Provider != "omniroute" || cfg.BaseURL != "http://127.0.0.1:20128/v1" || cfg.Listen != "127.0.0.1:9090" {
		t.Errorf("overrides básicos perdidos: %+v", cfg)
	}
	if got := cfg.KeyFor("omniroute"); got != "chave-ativa" {
		t.Errorf("CG_API_KEY no provider ativo: %q", got)
	}
	if got := cfg.KeyFor("openai"); got != "chave-openai" {
		t.Errorf("CG_OPENAI_API_KEY: %q", got)
	}
	if !cfg.Reduce.Enabled || cfg.Reduce.Percent != 70 || cfg.Reduce.Recency != 0.6 {
		t.Errorf("overrides de reduce perdidos: %+v", cfg.Reduce)
	}
	if cfg.Reduce.Mode != "trunc" {
		t.Errorf("mode = %q, quer trunc (case-insensitive)", cfg.Reduce.Mode)
	}
}
