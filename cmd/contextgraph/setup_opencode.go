package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"contextgraph/internal/opencode"
)

// runSetupOpenCode implementa `contextgraph setup-opencode`.
// Fluxo: extrai TODOS os provedores do OpenCode → gera config.yaml completa
// (com todas as chaves) → marca o provedor selecionado para rotear pelo proxy.
func runSetupOpenCode(args []string) {
	fs := flag.NewFlagSet("setup-opencode", flag.ExitOnError)
	cfgPath := fs.String("c", "config.yaml", "caminho da config do ContextGraph a gerar")
	provider := fs.String("p", "", "nome do provedor no OpenCode (padrão: primeiro encontrado)")
	listen := fs.String("l", "127.0.0.1:8080", "porta/endereco do proxy que o OpenCode deve usar")
	dryRun := fs.Bool("d", false, "mostra o que seria feito sem alterar nada")
	autoStart := fs.Bool("start", false, "inicia o proxy automaticamente após configurar")
	fs.Parse(args)

	pName := opencode.NormalizeProviderName(*provider)

	// Extrai TODOS os provedores do OpenCode.
	all, err := opencode.ExtractAllProviders()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aviso: nao foi possivel ler provedores do OpenCode: %v\n", err)
		fmt.Fprintln(os.Stderr, "  passe --p <provedor> e --c <config.yaml> manualmente.")
		os.Exit(1)
	}

	// Seleciona o provedor padrão: ja marcado > primeiro com apiKey.
	selectedProvider := pName
	if selectedProvider == "" {
		selectedProvider = opencode.SelectDefaultProvider(all)
	}
	if selectedProvider == "" {
		fmt.Fprintln(os.Stderr, "erro: nenhum provedor com baseURL+apiKey encontrado no OpenCode.")
		os.Exit(1)
	}

	proxyBase := "http://" + strings.TrimRight(*listen, "/") + "/v1"

	fmt.Println(">>> Setup automatico (opencode → proxy)")
	fmt.Printf("  provedor integrado : %s\n", selectedProvider)
	fmt.Printf("  proxy             : %s\n", proxyBase)
	fmt.Printf("  config            : %s\n", *cfgPath)

	fmt.Println("\n  Provedores detectados no OpenCode:")
	for _, p := range all.Providers {
		marker := "  "
		if p.Marked {
			marker = "✅ "
		}
		keyHint := ""
		if p.APIKey != "" {
			keyHint = fmt.Sprintf(" (chave: %s...)", strings.Repeat("*", 6))
		}
		fmt.Printf("    %s%s  →  %s%s\n", marker, p.Name, p.BaseURL, keyHint)
	}
	fmt.Println()

	// Gera config.yaml COM TODAS AS CHAVES dos provedores.
	if !*dryRun {
		if err := opencode.WriteProxyConfig(all, selectedProvider, *cfgPath); err != nil {
			fmt.Fprintf(os.Stderr, "erro ao gerar config: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  ✅ %s gerada com %d provedor(es)\n", *cfgPath, len(all.Providers))
	} else {
		fmt.Printf("\n  [dry-run] %s seria gerada.\n", *cfgPath)
		return
	}

	// Marca o OpenCode para rotear pelo proxy.
	result, err := opencode.Setup(proxyBase, selectedProvider, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		os.Exit(1)
	}

	fmt.Println()
	fmt.Println(result.Message)
	for _, w := range result.Warnings {
		fmt.Printf("  ⚠  %s\n", w)
	}
	if result.RollbackHint != "" {
		fmt.Println()
		fmt.Println(result.RollbackHint)
	}

	// Inicia o proxy automaticamente se solicitado ou se não estiver rodando.
	if *autoStart || shouldAutoStart() {
		fmt.Println()
		fmt.Println("Iniciando proxy...")
		// Usa caminho absoluto para evitar problemas de resolução de caminho.
		binPath := os.Args[0]
		if !strings.HasPrefix(binPath, "/") {
			if abs, err := os.Getwd(); err == nil {
				binPath = abs + "/" + binPath
			}
		}
		cmd := exec.Command(binPath, "serve", "-c", *cfgPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = os.Environ()
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "aviso: nao conseguiu iniciar o proxy: %v\n", err)
			fmt.Println("Rode manualmente: ./bin/contextgraph serve")
		} else {
			fmt.Printf("  ✅ proxy iniciado em %s (PID %d)\n", proxyBase, cmd.Process.Pid)
			fmt.Printf("  Para parar: kill %d ou ./bin/contextgraph teardown-opencode %s\n", cmd.Process.Pid, selectedProvider)
			fmt.Println("              e feche esta janela.")
		}
	} else {
		fmt.Println()
		fmt.Println("Proximos passos:")
		fmt.Println("  1. Inicie o proxy: ./bin/contextgraph serve")
		fmt.Println("  2. No OpenCode, desative compactacao se houver:")
		fmt.Println(`     "compaction": {"auto": false}`)
		fmt.Println("  3. Reinicie o OpenCode — as chamadas fluirão pelo proxy.")
	}
}

// shouldAutoStart retorna true quando o comando foi chamado via start --oc
// (detectamos pelo argumento "start" no argv).
func shouldAutoStart() bool {
	for _, arg := range os.Args {
		if arg == "start" {
			return true
		}
	}
	return false
}

// runTeardownOpenCode remove a marcacao do ContextGraph da config do OpenCode.
func runTeardownOpenCode(args []string) {
	fs := flag.NewFlagSet("teardown-opencode", flag.ExitOnError)
	provider := fs.String("p", "", "provedor a remover (padrao: procura o marcado)")
	dryRun := fs.Bool("d", false, "mostra o que seria feito sem alterar nada")
	fs.Parse(args)

	pName := opencode.NormalizeProviderName(*provider)

	fmt.Println("Removendo integracao do ContextGraph da config do OpenCode...")
	if pName != "" {
		fmt.Printf("  provedor : %s\n", pName)
	}

	if *dryRun {
		fmt.Println("\n[dry-run] nenhuma alteracao foi feita.")
		return
	}

	result, err := opencode.Teardown(pName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		os.Exit(1)
	}

	fmt.Println()
	fmt.Println(result.Message)
	if result.RollbackHint != "" {
		fmt.Println(result.RollbackHint)
	}
}

// healthCheck verifica se o proxy já está respondendo.
func healthCheck(listen string) bool {
	url := "http://" + listen + "/healthz"
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode == 200 && strings.Contains(string(body), "ok")
}
