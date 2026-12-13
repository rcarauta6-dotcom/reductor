package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"contextgraph/internal/opencode"
)

const statusFilePath = "contextgraph-status.json"

type StatusRecord struct {
	Integrated   bool             `json:"integrated"`
	Provider     string           `json:"provider"`
	BaseURL      string           `json:"base_url"`
	ProxyRunning bool             `json:"proxy_running"`
	ConfiguredAt string           `json:"configured_at"`
	LastCheckAt  string           `json:"last_check_at"`
	ConfigPath   string           `json:"config_path"`
	OpenCodePath string           `json:"opencode_path"`
	Warnings     []string         `json:"warnings,omitempty"`
	Providers    []ProviderStatus `json:"providers"`
}

type ProviderStatus struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Marked  bool   `json:"marked"`
	Active  bool   `json:"active"`
}

func runStatus(args []string) {
	opcPath := detectOpencodePath()
	cfgPath := filepath.Join(".", statusFilePath)
	now := time.Now().UTC().Format(time.RFC3339)

	configured, provider, _ := opencode.Status("http://127.0.0.1:8080/v1")
	proxyRunning := checkHealth("127.0.0.1:8080")

	var providers []ProviderStatus
	if opcPath != "" {
		all, err := opencode.ExtractAllProviders()
		if err == nil {
			activeModel := detectActiveModel(opcPath)
			for _, p := range all.Providers {
				ps := ProviderStatus{
					Name:    p.Name,
					BaseURL: p.BaseURL,
					Marked:  p.Marked,
					Active:  false,
				}
				if activeModel != "" && strings.HasPrefix(activeModel, p.Name) {
					ps.Active = true
				}
				providers = append(providers, ps)
			}
		}
	}

	status := StatusRecord{
		Integrated:   configured,
		Provider:     provider,
		BaseURL:      "http://127.0.0.1:8080/v1",
		ProxyRunning: proxyRunning,
		ConfiguredAt: readConfiguredAt(cfgPath),
		LastCheckAt:  now,
		ConfigPath:   cfgPath,
		OpenCodePath: opcPath,
		Providers:    providers,
	}

	if !configured {
		status.Warnings = append(status.Warnings,
			"Nenhuma integração marcada no OpenCode. Rode: ./bin/contextgraph setup-opencode")
	}
	if !proxyRunning {
		status.Warnings = append(status.Warnings,
			"Proxy não responde. Inicie com: ./bin/contextgraph serve")
	}
	if configured && provider != "" {
		status.Warnings = append(status.Warnings,
			fmt.Sprintf("Para reverter: ./bin/contextgraph teardown-opencode %s", provider))
	}

	saveStatus(cfgPath, status)
	printStatusSummary(status)
}

func printStatusSummary(s StatusRecord) {
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════╗")
	fmt.Println("║         ContextGraph — Status            ║")
	fmt.Println("╠══════════════════════════════════════════╣")

	prefix := "❌"
	if s.Integrated {
		prefix = "✅"
	}
	fmt.Printf("║  Integração : %-25s ║\n", prefix+" configurada")
	if s.Provider != "" {
		fmt.Printf("║  Provedor   : %-25s ║\n", s.Provider)
	}
	fmt.Printf("║  Proxy URL  : %-25s ║\n", s.BaseURL)

	prefix = "❌"
	if s.ProxyRunning {
		prefix = "✅"
	}
	fmt.Printf("║  Proxy      : %-25s ║\n", prefix+" "+boolStr(s.ProxyRunning))

	fmt.Println("║                                          ║")
	fmt.Println("║  Provedores no OpenCode:")
	for _, p := range s.Providers {
		marker := "    "
		if p.Marked {
			marker = "  ✅ "
		}
		if p.Active {
			marker = "  🎯 "
		}
		fmt.Printf("║    %s%-12s → %-20s║\n", marker, p.Name, p.BaseURL)
	}
	fmt.Println("╚══════════════════════════════════════════╝")
	fmt.Println()

	if len(s.Warnings) > 0 {
		for _, w := range s.Warnings {
			fmt.Printf("  ⚠  %s\n", w)
		}
		fmt.Println()
	}

	fmt.Printf("  Estado salvo em: %s\n", s.ConfigPath)
	fmt.Printf("  Última verificação: %s\n", s.LastCheckAt)
}

func detectOpencodePath() string {
	candidates := []string{
		funcOpencodePath(),
		filepath.Join(".", "opencode.json"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func funcOpencodePath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "opencode", "opencode.json")
}

func detectActiveModel(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return ""
	}
	modelRaw, ok := raw["model"]
	if !ok {
		return ""
	}
	var model string
	json.Unmarshal(modelRaw, &model)
	return model
}

func readConfiguredAt(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var s StatusRecord
	if err := json.Unmarshal(data, &s); err != nil {
		return ""
	}
	return s.ConfiguredAt
}

func saveStatus(path string, s StatusRecord) {
	now := time.Now().UTC().Format(time.RFC3339)
	s.LastCheckAt = now
	// Preserva configured_at da leitura anterior; define na primeira vez que integra.
	if s.ConfiguredAt == "" && s.Integrated {
		s.ConfiguredAt = now
	}
	out, _ := json.MarshalIndent(s, "", "  ")
	os.WriteFile(path, out, 0o644)
}

func boolStr(b bool) string {
	if b {
		return "rodando"
	}
	return "parado"
}
