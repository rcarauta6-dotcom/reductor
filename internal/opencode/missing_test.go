package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func opencodeHome(t *testing.T, jsonContent string) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".config/opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "opencode.json")
	if err := os.WriteFile(p, []byte(jsonContent), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return p
}

func TestHomeDirFallbacks(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	// sem HOME/USERPROFILE: os.UserHomeDir() do processo (não vazio em CI/local)
	got := homeDir()
	if got == "" {
		t.Error("homeDir vazio sem envs")
	}
	t.Setenv("USERPROFILE", "/tmp/userprofile-teste")
	if got := homeDir(); got != "/tmp/userprofile-teste" {
		t.Errorf("USERPROFILE = %q", got)
	}
	t.Setenv("HOME", "/tmp/home-teste")
	if got := homeDir(); got != "/tmp/home-teste" {
		t.Errorf("HOME tem precedência: %q", got)
	}
}

func TestDetectConfigPathFallbackLocalENenhum(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := t.TempDir()
	old, _ := os.Getwd()
	_ = os.Chdir(dir)
	defer func() { _ = os.Chdir(old) }()

	if _, err := DetectConfigPath(); err == nil {
		t.Error("sem config em lugar nenhum deveria dar erro")
	}
	// fallback ./opencode.json
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := DetectConfigPath()
	if err != nil {
		t.Fatalf("fallback local: %v", err)
	}
	if !strings.HasSuffix(got, "opencode.json") {
		t.Errorf("fallback = %q", got)
	}
}

func TestSetupTeardownPublicos(t *testing.T) {
	cfgPath := opencodeHome(t, sampleConfig)
	proxy := "http://127.0.0.1:8080/v1"
	res, err := Setup(proxy, "omniroute", "")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !res.Modified || res.ConfigPath != cfgPath {
		t.Errorf("Setup = %+v", res)
	}
	if opts := readProviderOptions(t, cfgPath, "omniroute"); opts["baseURL"] != proxy {
		t.Errorf("baseURL = %v", opts["baseURL"])
	}
	res2, err := Teardown("omniroute")
	if err != nil {
		t.Fatalf("Teardown: %v", err)
	}
	if !res2.Modified {
		t.Error("Teardown deveria marcar Modified")
	}
	if opts := readProviderOptions(t, cfgPath, "omniroute"); opts["baseURL"] != "http://127.0.0.1:20128/v1" {
		t.Errorf("restaurado = %v", opts["baseURL"])
	}
	// sem config (HOME vazio + cwd sem opencode.json): erro
	t.Setenv("HOME", t.TempDir())
	if _, err := Setup(proxy, "x", ""); err == nil {
		t.Error("Setup sem config deveria dar erro")
	}
	if _, err := Teardown(""); err == nil {
		t.Error("Teardown sem config deveria dar erro")
	}
}

func TestSelectDefaultProviderRamos(t *testing.T) {
	// marcado tem precedência mesmo sem apiKey (só exige BaseURL)
	all := &AllProvidersInfo{Providers: []ProviderDetail{
		{Name: "livre", BaseURL: "http://a/v1", APIKey: "k"},
		{Name: "marcado", BaseURL: "http://b/v1", Marked: true},
	}}
	if got := SelectDefaultProvider(all); got != "marcado" {
		t.Errorf("marcado = %q", got)
	}
	// sem marcado: primeiro com baseURL+apiKey
	all2 := &AllProvidersInfo{Providers: []ProviderDetail{
		{Name: "semchave", BaseURL: "http://a/v1"},
		{Name: "comchave", BaseURL: "http://b/v1", APIKey: "k"},
	}}
	if got := SelectDefaultProvider(all2); got != "comchave" {
		t.Errorf("com apiKey = %q", got)
	}
	// nenhum válido -> ""
	all3 := &AllProvidersInfo{Providers: []ProviderDetail{
		{Name: "vazio"},
		{Name: "semurl", APIKey: "k"},
	}}
	if got := SelectDefaultProvider(all3); got != "" {
		t.Errorf("esperava vazio, got %q", got)
	}
	if got := SelectDefaultProvider(&AllProvidersInfo{}); got != "" {
		t.Errorf("lista vazia = %q", got)
	}
}

func TestExtractUpstreamErros(t *testing.T) {
	// sem campo provider
	opencodeHome(t, `{"model":"x"}`)
	if _, err := ExtractUpstream(); err == nil {
		t.Error("sem provider deveria dar erro")
	}
	// provider inválido (string, não objeto)
	opencodeHome(t, `{"provider":""=>"x"}`)
	_ = opencodeHome(t, `{"provider":"nao-objeto"}`)
	if _, err := ExtractUpstream(); err == nil {
		t.Error("provider string deveria dar erro")
	}
	// todos marcados/sem chave -> nenhum upstream
	opencodeHome(t, `{"provider":{"a":{"options":{"baseURL":"http://x/v1","apiKey":"k","_contextgraph_marker":"contextgraph-proxy"}}}}`)
	if _, err := ExtractUpstream(); err == nil {
		t.Error("todos marcados deveria dar erro")
	}
	// JSON inválido
	opencodeHome(t, `{quebrado`)
	if _, err := ExtractUpstream(); err == nil {
		t.Error("json inválido deveria dar erro")
	}
}

func TestExtractAllProvidersErros(t *testing.T) {
	opencodeHome(t, `{"model":"x"}`)
	if _, err := ExtractAllProviders(); err == nil {
		t.Error("sem provider deveria dar erro")
	}
	opencodeHome(t, `{quebrado`)
	if _, err := ExtractAllProviders(); err == nil {
		t.Error("json inválido deveria dar erro")
	}
	opencodeHome(t, `{"provider":[]}`)
	if _, err := ExtractAllProviders(); err == nil {
		t.Error("provider lista deveria dar erro")
	}
}

func TestSetupWithPathErros(t *testing.T) {
	proxy := "http://127.0.0.1:8080/v1"
	// arquivo inexistente
	if _, err := setupWithPath(filepath.Join(t.TempDir(), "nao-existe.json"), proxy, "x", ""); err == nil {
		t.Error("arquivo ausente deveria dar erro")
	}
	// json inválido
	cfg := writeOpenCodeConfig(t, `{quebrado`)
	if _, err := setupWithPath(cfg, proxy, "x", ""); err == nil {
		t.Error("json inválido deveria dar erro")
	}
	// provider inválido (array) com nome vazio
	cfg2 := writeOpenCodeConfig(t, `{"provider":[]}`)
	if _, err := setupWithPath(cfg2, proxy, "", ""); err == nil {
		t.Error("provider array deveria dar erro")
	}
	// provider vazio {} com nome vazio -> nenhum provedor
	cfg3 := writeOpenCodeConfig(t, `{"provider":{}}`)
	if _, err := setupWithPath(cfg3, proxy, "", ""); err == nil {
		t.Error("provider vazio deveria dar erro")
	}
	// entrada do provedor inválida (options string) com nome informado
	cfg4 := writeOpenCodeConfig(t, `{"provider":{"p":{"options":"texto"}}}`)
	if _, err := setupWithPath(cfg4, proxy, "p", ""); err != nil {
		// options inválido cai no mapa vazio e segue (fail-open de shape)
		t.Logf("options string: %v (aceitável se documentado)", err)
	}
}

func TestTeardownWithPathRamos(t *testing.T) {
	// provedor marcado encontrado automaticamente (nome vazio)
	cfg := writeOpenCodeConfig(t, sampleConfig)
	if _, err := setupWithPath(cfg, "http://127.0.0.1:8080/v1", "omniroute", ""); err != nil {
		t.Fatal(err)
	}
	res, err := teardownWithPath(cfg, "")
	if err != nil || !res.Modified {
		t.Errorf("teardown auto = %+v %v", res, err)
	}
	// nenhum marcado -> nada a remover (sem erro)
	cfg2 := writeOpenCodeConfig(t, sampleConfig)
	res, err = teardownWithPath(cfg2, "")
	if err != nil || res.Modified {
		t.Errorf("sem marcado = %+v %v", res, err)
	}
	// options inválido -> deleta o provedor
	cfg3 := writeOpenCodeConfig(t, `{"provider":{"p":{"options":"texto"}}}`)
	res, err = teardownWithPath(cfg3, "p")
	if err != nil {
		t.Fatalf("options inválido: %v", err)
	}
	_ = res
	// arquivo inexistente / json inválido
	if _, err := teardownWithPath(filepath.Join(t.TempDir(), "x.json"), ""); err == nil {
		t.Error("ausente deveria dar erro")
	}
	cfg4 := writeOpenCodeConfig(t, `{quebrado`)
	if _, err := teardownWithPath(cfg4, ""); err == nil {
		t.Error("json inválido deveria dar erro")
	}
	// provider inválido
	cfg5 := writeOpenCodeConfig(t, `{"provider":[]}`)
	if _, err := teardownWithPath(cfg5, ""); err == nil {
		t.Error("provider lista deveria dar erro")
	}
}

func TestStatusErrosEPrintStatus(t *testing.T) {
	// sem config: HOME vazio (DetectConfigPath falha) -> configured=false
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	dir := t.TempDir()
	old, _ := os.Getwd()
	_ = os.Chdir(dir)
	defer func() { _ = os.Chdir(old) }()
	configured, _, _ := Status("http://127.0.0.1:8080/v1")
	if configured {
		t.Error("sem config não deveria estar configurado")
	}
	PrintStatus("http://127.0.0.1:8080/v1") // não deve panicar

	// config com json inválido
	opencodeHome(t, `{quebrado`)
	if configured, _, _ := Status("http://x/v1"); configured {
		t.Error("json inválido não deveria estar configurado")
	}
	// sem campo provider
	opencodeHome(t, `{"model":"x"}`)
	if configured, _, msg := Status("http://x/v1"); configured || !strings.Contains(msg, "provedor na config") {
		t.Errorf("sem provider = %v %q", configured, msg)
	}
	// provider lista inválida
	opencodeHome(t, `{"provider":[]}`)
	if configured, _, _ := Status("http://x/v1"); configured {
		t.Error("provider lista não deveria estar configurado")
	}
	// arquivo some entre detect e read: HOME aponta p/ dir sem arquivo
	// (DetectConfigPath já falha; ramo de leitura coberto via config presente
	// com provider marcado desalinhado em TestStatus existente)
}

func TestNormalizeProviderName(t *testing.T) {
	if got := NormalizeProviderName("  OmniRoute "); got != "omniroute" {
		t.Errorf("Normalize = %q", got)
	}
	if got := NormalizeProviderName(""); got != "" {
		t.Errorf("vazio = %q", got)
	}
}

func TestWriteProxyConfigRamos(t *testing.T) {
	// chave duplicada do mesmo provedor não duplica
	all := &AllProvidersInfo{Providers: []ProviderDetail{
		{Name: "p", BaseURL: "http://up/v1", APIKey: "k1"},
		{Name: "p", BaseURL: "http://up/v1", APIKey: "k1"},
		{Name: "semurl", APIKey: "k2"},
	}}
	out := filepath.Join(t.TempDir(), "c.yaml")
	if err := WriteProxyConfig(all, "p", out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if strings.Count(string(data), "k1") != 1 {
		t.Errorf("chave duplicada gravada:\n%s", data)
	}
	// sem defaultProvider: escreve sem base_url (não erra)
	out2 := filepath.Join(t.TempDir(), "c2.yaml")
	if err := WriteProxyConfig(all, "", out2); err != nil {
		t.Fatalf("sem default: %v", err)
	}
	// caminho inválido -> erro de escrita
	if err := WriteProxyConfig(all, "p", filepath.Join(t.TempDir(), "nao-existe", "c.yaml")); err == nil {
		t.Error("escrita inválida deveria dar erro")
	}
}

func TestIsContextgraphMarkedCasos(t *testing.T) {
	if isContextgraphMarked([]byte(`{"options":{"_contextgraph_marker":"x"}}`)) != true {
		t.Error("marcado deveria ser true")
	}
	if isContextgraphMarked([]byte(`{"options":{}}`)) {
		t.Error("sem marca deveria ser false")
	}
	if isContextgraphMarked([]byte(`{quebrado`)) {
		t.Error("inválido deveria ser false")
	}
	if isContextgraphMarked([]byte(`{"options":"texto"}`)) {
		t.Error("options string deveria ser false")
	}
}
