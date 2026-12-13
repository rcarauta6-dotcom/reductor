// Package opencode cuida da manipulação da configuração do OpenCode:
// ler, injetar o proxy ContextGraph como base_url e marcar para reverter.
package opencode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	defaultConfigPath = ".config/opencode/opencode.json"
	contextgraphMarker = "contextgraph-proxy"
)

type opencodeConfig struct {
	Raw map[string]json.RawMessage `json:"-"`
}

// ProviderEntry representa um provedor na config do OpenCode.
type ProviderEntry struct {
	Name    string          `json:"name"`
	Options json.RawMessage `json:"options"`
	Models  json.RawMessage `json:"models"`
	NPM     string          `json:"npm"`
}

// SetupResult resume o que foi feito (ou não) pela configuração.
type SetupResult struct {
	ConfigPath   string
	Modified     bool
	Message      string
	Warnings     []string
	RollbackHint string
}

// DetectConfigPath procura a config do OpenCode nos locais esperados.
func DetectConfigPath() (string, error) {
	candidates := []string{
		filepath.Join(homeDir(), defaultConfigPath),
		filepath.Join(".", "opencode.json"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("config do OpenCode não encontrada; busque em:\n  %s\n  %s",
		candidates[0], candidates[1])
}

func homeDir() string {
	if v := os.Getenv("HOME"); v != "" {
		return v
	}
	if v := os.Getenv("USERPROFILE"); v != "" {
		return v
	}
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

// ExtractUpstream lê o provedor ativo no OpenCode e devolve os dados do
// upstream (provedor, base_url e apiKey) para que o proxy ContextGraph possa
// apontar para o mesmo destino. Retorna erro se nenhum provedor com apiKey
// for encontrado.
type UpstreamInfo struct {
	Provider string
	BaseURL  string
	APIKey   string
	ConfigPath string
}

func ExtractUpstream() (*UpstreamInfo, error) {
	cfgPath, err := DetectConfigPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("ler config do OpenCode em %q: %w", cfgPath, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("JSON inválido em %q: %w", cfgPath, err)
	}
	provRaw, ok := raw["provider"]
	if !ok {
		return nil, fmt.Errorf("campo 'provider' ausente na config do OpenCode")
	}
	var providers map[string]json.RawMessage
	if err := json.Unmarshal(provRaw, &providers); err != nil {
		return nil, fmt.Errorf("provedores inválidos: %w", err)
	}
	for name, entryRaw := range providers {
		var entry ProviderEntry
		if err := json.Unmarshal(entryRaw, &entry); err != nil {
			continue
		}
		var opts map[string]interface{}
		if err := json.Unmarshal(entry.Options, &opts); err != nil {
			continue
		}
		baseURL, _ := opts["baseURL"].(string)
		apiKey, _ := opts["apiKey"].(string)
		if baseURL == "" || apiKey == "" {
			continue
		}
		// Ignora provedores já marcados pelo ContextGraph (evita loop).
		if _, marked := opts["_contextgraph_marker"]; marked {
			continue
		}
		return &UpstreamInfo{
			Provider:   name,
			BaseURL:    baseURL,
			APIKey:     apiKey,
			ConfigPath: cfgPath,
		}, nil
	}
	return nil, fmt.Errorf("nenhum provedor com base_url + apiKey encontrados em %s", cfgPath)
}

// AllProvidersInfo retorna todos os provedores do OpenCode com seus dados
// (baseURL, apiKey, se está marcado pelo ContextGraph). Usado para gerar uma
// config.yaml completa com todas as chaves necessarias.
type AllProvidersInfo struct {
	ConfigPath string
	Providers  []ProviderDetail
}

type ProviderDetail struct {
	Name    string
	BaseURL string
	APIKey  string
	Marked  bool
}

func ExtractAllProviders() (*AllProvidersInfo, error) {
	cfgPath, err := DetectConfigPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("ler config do OpenCode em %q: %w", cfgPath, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("JSON inválido em %q: %w", cfgPath, err)
	}
	provRaw, ok := raw["provider"]
	if !ok {
		return nil, fmt.Errorf("campo 'provider' ausente na config do OpenCode")
	}
	var providers map[string]json.RawMessage
	if err := json.Unmarshal(provRaw, &providers); err != nil {
		return nil, fmt.Errorf("provedores inválidos: %w", err)
	}
	info := &AllProvidersInfo{ConfigPath: cfgPath}
	for name, entryRaw := range providers {
		var entry ProviderEntry
		if err := json.Unmarshal(entryRaw, &entry); err != nil {
			continue
		}
		var opts map[string]interface{}
		if err := json.Unmarshal(entry.Options, &opts); err != nil {
			continue
		}
		baseURL, _ := opts["baseURL"].(string)
		apiKey, _ := opts["apiKey"].(string)
		marked := false
		if _, ok := opts["_contextgraph_marker"]; ok {
			marked = true
			// Se marcado, o baseURL é o proxy; recupera o upstream original
			// para que o proxy não aponte para si mesmo (loop infinito).
			if orig, ok := opts["_contextgraph_original_baseurl"].(string); ok && orig != "" {
				baseURL = orig
			}
		}
		info.Providers = append(info.Providers, ProviderDetail{
			Name:    name,
			BaseURL: baseURL,
			APIKey:  apiKey,
			Marked:  marked,
		})
	}
	return info, nil
}

// SelectDefaultProvider escolhe o provedor a usar no ContextGraph: prefere um
// ja marcado (integração anterior), senão o primeiro nao-marcado com apiKey.
func SelectDefaultProvider(all *AllProvidersInfo) string {
	for _, p := range all.Providers {
		if p.Marked && p.BaseURL != "" {
			return p.Name
		}
	}
	for _, p := range all.Providers {
		if p.BaseURL != "" && p.APIKey != "" {
			return p.Name
		}
	}
	return ""
}

// WriteProxyConfig gera um config.yaml completo do ContextGraph com TODOS os
// provedores detectados do OpenCode (baseURL + apiKey de cada um). Isso permite
// que o proxy roteie corretamente baseado no prefixo do modelo (ex: "9router/TST"
// usa a chave do 9router; modelos sem prefixo usam o provedor padrao).
func WriteProxyConfig(all *AllProvidersInfo, defaultProvider, outPath string) error {
	const listen = "127.0.0.1:8080"
	// URL do proprio proxy: nunca apontar o upstream para ela (loop infinito).
	proxySelf := "http://" + listen + "/v1"
	cfg := map[string]any{
		"provider":           defaultProvider,
		"listen":             listen,
		"timeout_non_stream": "30s",
		"timeout_stream":     "10m",
		"log_level":          "info",
	}
	// Agrupa URLs unicos por provedor e coleta todas as chaves disponiveis.
	keys := make(map[string][]string)
	urlFor := make(map[string]string)
	for _, p := range all.Providers {
		// Coleta a chave mesmo quando a URL for auto-referencia.
		if p.APIKey != "" {
			// Evita duplicatas.
			found := false
			for _, k := range keys[p.Name] {
				if k == p.APIKey {
					found = true
					break
				}
			}
			if !found {
				keys[p.Name] = append(keys[p.Name], p.APIKey)
			}
		}
		if p.BaseURL == "" {
			continue
		}
		// Guarda: descarta upstream que aponta para o proprio proxy.
		if strings.TrimRight(p.BaseURL, "/") == strings.TrimRight(proxySelf, "/") {
			continue
		}
		urlFor[p.Name] = p.BaseURL
	}
	// O base_url padrao eh o do provedor selecionado.
	if defaultProvider != "" {
		upstream, ok := urlFor[defaultProvider]
		if !ok {
			return fmt.Errorf(
				"provedor %q não tem upstream válido (aponta para o próprio proxy em %s). Rode 'contextgraph teardown-opencode %q' e tente de novo.",
				defaultProvider, proxySelf, defaultProvider)
		}
		cfg["base_url"] = upstream
	}
	if len(keys) > 0 {
		cfg["keys"] = keys
	}
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(outPath, out, 0o600); err != nil {
		return fmt.Errorf("escrever %q: %w", outPath, err)
	}
	return nil
}


// Setup configura o OpenCode para rotear pelo proxy ContextGraph.
// pointToProxy: URL base do proxy (ex. http://127.0.0.1:8080/v1).
// providerName: nome do provedor no OpenCode a ser atualizado (ex. "omniroute").
// apiKey: chave a usar (se vazia, preserva a existente).
func Setup(pointToProxy, providerName, apiKey string) (*SetupResult, error) {
	cfgPath, err := DetectConfigPath()
	if err != nil {
		return nil, err
	}
	return setupWithPath(cfgPath, pointToProxy, providerName, apiKey)
}

func setupWithPath(cfgPath, pointToProxy, providerName, apiKey string) (*SetupResult, error) {
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("ler config do OpenCode em %q: %w", cfgPath, err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("JSON inválido em %q: %w", cfgPath, err)
	}

	result := &SetupResult{ConfigPath: cfgPath}

	provRaw, hasProv := raw["provider"]

	// Se providerName for vazio, usa o primeiro provedor encontrado.
	if providerName == "" {
		if !hasProv {
			return nil, fmt.Errorf("campo \"provider\" ausente na config")
		}
		var provMap map[string]json.RawMessage
		if err := json.Unmarshal(provRaw, &provMap); err != nil {
			return nil, fmt.Errorf("campo \"provider\" inválido na config")
		}
		for k := range provMap {
			providerName = k
			break
		}
		if providerName == "" {
			return nil, fmt.Errorf("nenhum provedor encontrado na config do OpenCode")
		}
	}

	var providers map[string]json.RawMessage
	if hasProv {
		if err := json.Unmarshal(provRaw, &providers); err != nil {
			return nil, fmt.Errorf("provedores inválidos no JSON: %w", err)
		}
	} else {
		providers = make(map[string]json.RawMessage)
		raw["provider"] = json.RawMessage("{}")
	}

	entryRaw, hasEntry := providers[providerName]
	var entry ProviderEntry
	if hasEntry {
		if err := json.Unmarshal(entryRaw, &entry); err != nil {
			return nil, fmt.Errorf("provedor %q inválido: %w", providerName, err)
		}
	}

	var newOptions map[string]interface{}
	if err := json.Unmarshal(entry.Options, &newOptions); err != nil {
		newOptions = make(map[string]interface{})
	}

	oldURL, _ := newOptions["baseURL"].(string)
	newOptions["baseURL"] = pointToProxy
	newOptions["_contextgraph_marker"] = contextgraphMarker
	if oldURL != "" && oldURL != pointToProxy {
		newOptions["_contextgraph_original_baseurl"] = oldURL
	}
	if apiKey != "" {
		newOptions["apiKey"] = apiKey
	} else if oldKey, ok := newOptions["apiKey"].(string); ok && oldKey != "" {
		newOptions["apiKey"] = oldKey // preserva chave existente
	}

	optsBytes, _ := json.Marshal(newOptions)
	entry.Options = optsBytes
	entry.Name = providerName
	providers[providerName] = mustMarshal(entry)

	raw["provider"] = mustMarshal(providers)
	result.Modified = true

	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("serializar config: %w", err)
	}

	tmp := cfgPath + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return nil, fmt.Errorf("escrever config temporária: %w", err)
	}
	if err := os.Rename(tmp, cfgPath); err != nil {
		os.Remove(tmp)
		return nil, fmt.Errorf("substituir config: %w", err)
	}

	result.Message = fmt.Sprintf(
		"OpenCode configurado → proxy em %s\n  provedor: %s\n  base_url: %s\n  config: %s",
		pointToProxy, providerName, pointToProxy, cfgPath,
	)
	result.RollbackHint = fmt.Sprintf(
		"para reverter: `contextgraph teardown-opencode %s` ou edite %s manualmente",
		providerName, cfgPath,
	)

	if oldURL != "" && oldURL != pointToProxy {
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("base_url anterior (%s) foi sobrescrita por %s", oldURL, pointToProxy))
	}

	return result, nil
}

// Teardown remove a marca do ContextGraph e restaura a base_url original
// quando possível. Se não houver original registrado, limpa a marca.
func Teardown(providerName string) (*SetupResult, error) {
	cfgPath, err := DetectConfigPath()
	if err != nil {
		return nil, err
	}
	return teardownWithPath(cfgPath, providerName)
}

func teardownWithPath(cfgPath, providerName string) (*SetupResult, error) {
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("ler config do OpenCode em %q: %w", cfgPath, err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("JSON inválido em %q: %w", cfgPath, err)
	}

	result := &SetupResult{ConfigPath: cfgPath}

	provRaw, ok := raw["provider"]
	if !ok {
		result.Message = "nenhum provider encontrado; nada para remover."
		return result, nil
	}

	var providers map[string]json.RawMessage
	if err := json.Unmarshal(provRaw, &providers); err != nil {
		return nil, fmt.Errorf("provedores inválidos: %w", err)
	}

	if providerName == "" {
		for k := range providers {
			if isContextgraphMarked(providers[k]) {
				providerName = k
				break
			}
		}
	}

	if providerName == "" {
		result.Message = "nenhum provedor marcado pelo ContextGraph encontrado; nada para remover."
		return result, nil
	}

	entryRaw := providers[providerName]
	var entry ProviderEntry
	if err := json.Unmarshal(entryRaw, &entry); err != nil {
		return nil, err
	}

	var opts map[string]interface{}
	if err := json.Unmarshal(entry.Options, &opts); err != nil {
		delete(providers, providerName)
	} else {
		delete(opts, "_contextgraph_marker")
		if orig, ok := opts["_contextgraph_original_baseurl"]; ok {
			opts["baseURL"] = orig
			delete(opts, "_contextgraph_original_baseurl")
		}
		entry.Options = mustMarshal(opts)
		entry.Name = providerName
		providers[providerName] = mustMarshal(entry)
	}

	raw["provider"] = mustMarshal(providers)
	out, _ := json.MarshalIndent(raw, "", "  ")
	tmp := cfgPath + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, cfgPath); err != nil {
		os.Remove(tmp)
		return nil, err
	}

	result.Modified = true
	result.Message = fmt.Sprintf("provedor %q desmarcado do ContextGraph em %s", providerName, cfgPath)
	result.RollbackHint = "reinicie o OpenCode para aplicar as alterações."
	return result, nil
}

// StatusCheca se o OpenCode está atualmente configurado para usar o proxy.
func Status(proxyBaseURL string) (configured bool, provider string, msg string) {
	cfgPath, err := DetectConfigPath()
	if err != nil {
		return false, "", "config do OpenCode não encontrada: " + err.Error()
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return false, "", "não foi possível ler a config: " + err.Error()
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return false, "", "JSON inválido"
	}
	provRaw, ok := raw["provider"]
	if !ok {
		return false, "", "nenhum provedor na config"
	}
	var providers map[string]json.RawMessage
	if err := json.Unmarshal(provRaw, &providers); err != nil {
		return false, "", "provedores inválidos"
	}
	for name, entryRaw := range providers {
		if !isContextgraphMarked(entryRaw) {
			continue
		}
		var opts struct {
			BaseURL string `json:"baseURL"`
		}
		var entry ProviderEntry
		if err := json.Unmarshal(entryRaw, &entry); err != nil {
			continue
		}
		_ = json.Unmarshal(entry.Options, &opts)
		if opts.BaseURL == proxyBaseURL {
			return true, name, fmt.Sprintf("OK — provedor %q aponta para %s em %s", name, proxyBaseURL, cfgPath)
		}
		return true, name, fmt.Sprintf("DESALINHADO — provedor %q aponta para %s (esperado %s) em %s",
			name, opts.BaseURL, proxyBaseURL, cfgPath)
	}
	return false, "", fmt.Sprintf("Nenhuma integração marcada encontrada em %s", cfgPath)
}

func isContextgraphMarked(raw json.RawMessage) bool {
	var entry ProviderEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return false
	}
	var opts map[string]interface{}
	if err := json.Unmarshal(entry.Options, &opts); err != nil {
		return false
	}
	_, marked := opts["_contextgraph_marker"]
	return marked
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// PrintStatus exibe o status de forma legível no terminal.
func PrintStatus(proxyBaseURL string) {
	configured, provider, msg := Status(proxyBaseURL)
	prefix := "  ❌"
	if configured {
		prefix = "  ✅"
	}
	fmt.Println(prefix, msg)
	if configured && provider != "" {
		fmt.Printf("  provedor integrado: %s\n", provider)
		fmt.Println("  para desconectar: contextgraph teardown-opencode")
	}
}

// NormalizeProviderName retorna uma versão canônica do nome do provedor
// (minúsculas, sem espaços extras).
func NormalizeProviderName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
