package opencode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOpenCodeConfig(t *testing.T, jsonContent string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "opencode.json")
	if err := os.WriteFile(p, []byte(jsonContent), 0o600); err != nil {
		t.Fatalf("escrever config: %v", err)
	}
	return p
}

func readProviderOptions(t *testing.T, cfgPath, provider string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ler config: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	providers := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw["provider"], &providers); err != nil {
		t.Fatalf("provider inválido: %v", err)
	}
	var entry ProviderEntry
	if err := json.Unmarshal(providers[provider], &entry); err != nil {
		t.Fatalf("provedor %q inválido: %v", provider, err)
	}
	var opts map[string]interface{}
	if err := json.Unmarshal(entry.Options, &opts); err != nil {
		t.Fatalf("options inválidas: %v", err)
	}
	return opts
}

const sampleConfig = `{
  "provider": {
    "omniroute": {
      "options": {"baseURL": "http://127.0.0.1:20128/v1", "apiKey": "chave-real"},
      "models": {}
    },
    "outro": {
      "options": {"baseURL": "http://127.0.0.1:9999/v1", "apiKey": "outra-chave"},
      "models": {}
    }
  }
}`

// copyFile copia src para dst (o stdlib não tem os.CopyFile).
func copyFile(t *testing.T, dst, src string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("ler %s: %v", src, err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatalf("escrever %s: %v", dst, err)
	}
}

func TestSetupTeardownRoundtrip(t *testing.T) {
	cfg := writeOpenCodeConfig(t, sampleConfig)
	proxy := "http://127.0.0.1:8080/v1"

	res, err := setupWithPath(cfg, proxy, "omniroute", "")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if !res.Modified {
		t.Error("setup deveria marcar Modified")
	}
	opts := readProviderOptions(t, cfg, "omniroute")
	if opts["baseURL"] != proxy {
		t.Errorf("baseURL = %v, quer o proxy", opts["baseURL"])
	}
	if _, marked := opts["_contextgraph_marker"]; !marked {
		t.Error("marca do ContextGraph ausente")
	}
	if orig, _ := opts["_contextgraph_original_baseurl"].(string); orig != "http://127.0.0.1:20128/v1" {
		t.Errorf("URL original preservada = %q", orig)
	}
	if opts["apiKey"] != "chave-real" {
		t.Errorf("apiKey deveria ser preservada, got %v", opts["apiKey"])
	}

	// Provedor não-mencionado não pode ser tocado.
	if optsOutro := readProviderOptions(t, cfg, "outro"); optsOutro["baseURL"] != "http://127.0.0.1:9999/v1" {
		t.Errorf("provedor 'outro' foi modificado: %v", optsOutro)
	}

	// Teardown restaura.
	if _, err := teardownWithPath(cfg, "omniroute"); err != nil {
		t.Fatalf("teardown: %v", err)
	}
	restored := readProviderOptions(t, cfg, "omniroute")
	if restored["baseURL"] != "http://127.0.0.1:20128/v1" {
		t.Errorf("baseURL após teardown = %v", restored["baseURL"])
	}
	if _, marked := restored["_contextgraph_marker"]; marked {
		t.Error("marca deveria ter sido removida no teardown")
	}
	if _, orig := restored["_contextgraph_original_baseurl"]; orig {
		t.Error("URL original deveria ter sido consumida no teardown")
	}
}

func TestSetupFirstProviderWhenNameEmpty(t *testing.T) {
	cfg := writeOpenCodeConfig(t, `{
  "provider": {
    "unico": {"options": {"baseURL": "http://x:1/v1", "apiKey": "k"}}
  }
}`)
	if _, err := setupWithPath(cfg, "http://127.0.0.1:8080/v1", "", "nova-chave"); err != nil {
		t.Fatalf("setup sem nome: %v", err)
	}
	opts := readProviderOptions(t, cfg, "unico")
	if opts["apiKey"] != "nova-chave" {
		t.Errorf("apiKey informada deveria valer, got %v", opts["apiKey"])
	}
}

func TestSetupNoProviderNoNameFails(t *testing.T) {
	cfg := writeOpenCodeConfig(t, `{"outro": 1}`)
	if _, err := setupWithPath(cfg, "http://127.0.0.1:8080/v1", "", ""); err == nil {
		t.Fatal("config sem 'provider' e sem nome deveria falhar")
	}
}

func TestStatus(t *testing.T) {
	cfg := writeOpenCodeConfig(t, sampleConfig)
	proxy := "http://127.0.0.1:8080/v1"
	if _, err := setupWithPath(cfg, proxy, "omniroute", ""); err != nil {
		t.Fatalf("setup: %v", err)
	}
	// Status usa DetectConfigPath (HOME) — aponta HOME para o temp.
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config/opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, filepath.Join(home, ".config/opencode/opencode.json"), cfg)

	configured, name, msg := Status(proxy)
	if !configured || name != "omniroute" {
		t.Errorf("Status = %v, %q (%s)", configured, name, msg)
	}
	if _, _, msg = Status("http://127.0.0.1:7777/v1"); !strings.Contains(msg, "DESALINHADO") {
		t.Errorf("URL diferente deveria reportar DESALINHADO: %s", msg)
	}
	if _, err := teardownWithPath(filepath.Join(home, ".config/opencode/opencode.json"), "omniroute"); err != nil {
		t.Fatal(err)
	}
	if configured, _, msg = Status(proxy); configured {
		t.Errorf("após teardown não deveria estar configurado: %s", msg)
	}
}

func TestExtractUpstreamSkipsMarked(t *testing.T) {
	cfg := writeOpenCodeConfig(t, sampleConfig)
	if _, err := setupWithPath(cfg, "http://127.0.0.1:8080/v1", "omniroute", ""); err != nil {
		t.Fatalf("setup: %v", err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config/opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, filepath.Join(home, ".config/opencode/opencode.json"), cfg)

	up, err := ExtractUpstream()
	if err != nil {
		t.Fatalf("ExtractUpstream: %v", err)
	}
	if up.Provider != "outro" {
		t.Errorf("deveria pular o marcado e achar 'outro', got %q", up.Provider)
	}
	if up.BaseURL != "http://127.0.0.1:9999/v1" {
		t.Errorf("upstream = %s", up.BaseURL)
	}
}

func TestExtractAllProvidersRestoresOriginal(t *testing.T) {
	cfg := writeOpenCodeConfig(t, sampleConfig)
	if _, err := setupWithPath(cfg, "http://127.0.0.1:8080/v1", "omniroute", ""); err != nil {
		t.Fatalf("setup: %v", err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config/opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, filepath.Join(home, ".config/opencode/opencode.json"), cfg)

	all, err := ExtractAllProviders()
	if err != nil {
		t.Fatalf("ExtractAllProviders: %v", err)
	}
	byName := map[string]ProviderDetail{}
	for _, p := range all.Providers {
		byName[p.Name] = p
	}
	omni, ok := byName["omniroute"]
	if !ok {
		t.Fatalf("provedor omniroute ausente em %v", all.Providers)
	}
	if !omni.Marked {
		t.Error("omniroute deveria estar marcado")
	}
	if omni.BaseURL != "http://127.0.0.1:20128/v1" {
		t.Errorf("URL original recuperada = %q (deveria ser o upstream, não o proxy)", omni.BaseURL)
	}
	if def := SelectDefaultProvider(all); def != "omniroute" {
		t.Errorf("SelectDefaultProvider = %q, quer omniroute (marcado)", def)
	}
}

func TestWriteProxyConfig(t *testing.T) {
	all := &AllProvidersInfo{
		Providers: []ProviderDetail{
			{Name: "omniroute", BaseURL: "http://127.0.0.1:20128/v1", APIKey: "k1", Marked: true},
			{Name: "9router", BaseURL: "http://127.0.0.1:20128/v1", APIKey: "k2"},
			{Name: "selfref", BaseURL: "http://127.0.0.1:8080/v1", APIKey: "k3"},
		},
	}
	out := filepath.Join(t.TempDir(), "config.yaml")
	if err := WriteProxyConfig(all, "omniroute", out); err != nil {
		t.Fatalf("WriteProxyConfig: %v", err)
	}
	data, _ := os.ReadFile(out)
	text := string(data)
	for _, want := range []string{"omniroute", "k1", "k2", "k3", "http://127.0.0.1:20128/v1"} {
		if !strings.Contains(text, want) {
			t.Errorf("config.yaml gerado não contém %q:\n%s", want, text)
		}
	}
	// A URL auto-referente do próprio proxy nunca deve virar base_url.
	// (a chave k3 do provedor selfref é coletada de propósito, p/ rotear por prefixo)
	if strings.Contains(text, "base_url: http://127.0.0.1:8080") {
		t.Error("base_url apontou para o próprio proxy (loop):\n" + text)
	}

	// Provedor default sem upstream válido deve falhar.
	bad := &AllProvidersInfo{Providers: []ProviderDetail{
		{Name: "selfref", BaseURL: "http://127.0.0.1:8080/v1", APIKey: "k3"},
	}}
	if err := WriteProxyConfig(bad, "selfref", out); err == nil {
		t.Error("provedor auto-referente como default deveria rejeitar")
	}
}

func TestDetectConfigPathFromHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	p := filepath.Join(home, ".config/opencode/opencode.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := DetectConfigPath()
	if err != nil {
		t.Fatalf("DetectConfigPath: %v", err)
	}
	if got != p {
		t.Errorf("DetectConfigPath = %q, quer %q", got, p)
	}
}

func TestTeardownNoProvider(t *testing.T) {
	cfg := writeOpenCodeConfig(t, `{"outra_coisa": 1}`)
	res, err := teardownWithPath(cfg, "")
	if err != nil {
		t.Fatalf("teardown: %v", err)
	}
	if res.Modified {
		t.Error("sem provedores, teardown não deveria marcar Modified")
	}
}
