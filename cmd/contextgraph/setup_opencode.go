package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"contextgraph/internal/opencode"
)

// runSetupOpenCode implementa `contextgraph setup-opencode`: sai com código
// 1 em caso de falha (erro de leitura/seleção/escrita ou de Setup).
func runSetupOpenCode(args []string) {
	if code := runSetupOpenCodeE(args, nil); code != 0 {
		os.Exit(code)
	}
}

// runSetupOpenCodeE é o corpo de runSetupOpenCode retornando o código de
// saída. startProxy, quando não-nil, substitui o spawn do subprocesso do
// proxy (testes): recebe o caminho do binário, as flags e o config.
func runSetupOpenCodeE(args []string, startProxy func(binPath string, flags []string, cfgPath string) error) int {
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
		return 1
	}

	// Seleciona o provedor padrão: ja marcado > primeiro com apiKey.
	selectedProvider := pName
	if selectedProvider == "" {
		selectedProvider = opencode.SelectDefaultProvider(all)
	}
	if selectedProvider == "" {
		fmt.Fprintln(os.Stderr, "erro: nenhum provedor com baseURL+apiKey encontrado no OpenCode.")
		return 1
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
			return 1
		}
		fmt.Printf("  ✅ %s gerada com %d provedor(es)\n", *cfgPath, len(all.Providers))
	} else {
		fmt.Printf("\n  [dry-run] %s seria gerada.\n", *cfgPath)
		return 0
	}

	// Marca o OpenCode para rotear pelo proxy.
	result, err := opencode.Setup(proxyBase, selectedProvider, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		return 1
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
	// Guarda anti-loop: sob "go test" o binário é .test. Se um startProxy
	// foi injetado (testes), spawn é seguro (não é subprocesso real). Mas
	// quando startProxy é nil (spawn real), nunca dispare abreviado de
	// .test — reexecutaria a suíte inteira em loop (fork bomb). Testes
	// devem sempre injetar startProxy; caminho nil sob .test só avisa.
	if *autoStart || shouldAutoStart() {
		if startProxy == nil && ehBinarioDeTeste(os.Args[0]) {
			fmt.Fprintln(os.Stderr, "aviso: sob teste (binario .test) o proxy nao e iniciado automaticamente; rode 'contextgraph serve' separadamente.")
			return 0
		}
		fmt.Println()
		fmt.Println("Iniciando proxy...")
		// Usa caminho absoluto para evitar problemas de resolução de caminho.
		binPath := os.Args[0]
		if !strings.HasPrefix(binPath, "/") {
			if abs, err := os.Getwd(); err == nil {
				binPath = abs + "/" + binPath
			}
		}
		flags := []string{"serve", "-c", *cfgPath}
		if startProxy != nil {
			if err := startProxy(binPath, flags, *cfgPath); err != nil {
				fmt.Fprintf(os.Stderr, "aviso: nao conseguiu iniciar o proxy: %v\n", err)
				fmt.Println("Rode manualmente: ./bin/contextgraph serve")
			} else {
				fmt.Printf("  ✅ proxy iniciado em %s\n", proxyBase)
				fmt.Printf("  Para parar: ./bin/contextgraph teardown-opencode %s e feche a janela do proxy.\n", selectedProvider)
			}
		} else if err := spawnServe(binPath, flags); err != nil {
			fmt.Fprintf(os.Stderr, "aviso: nao conseguiu iniciar o proxy: %v\n", err)
			fmt.Println("Rode manualmente: ./bin/contextgraph serve")
		} else {
			fmt.Printf("  ✅ proxy iniciado em %s\n", proxyBase)
			fmt.Printf("  Para parar: ./bin/contextgraph teardown-opencode %s e feche a janela do proxy.\n", selectedProvider)
		}
	} else {
		fmt.Println()
		fmt.Println("Proximos passos:")
		fmt.Println("  1. Inicie o proxy: ./bin/contextgraph serve")
		fmt.Println("  2. No OpenCode, desative compactacao se houver:")
		fmt.Println(`     "compaction": {"auto": false}`)
		fmt.Println("  3. Reinicie o OpenCode — as chamadas fluirão pelo proxy.")
	}
	return 0
}

// ehBinarioDeTeste indica que o caminho é o binário de teste ("go test").
// Sob "go test", os.Args[0] é o binário .test: disparar "serve" nele
// reexecuta a suíte inteira em loop (fork bomb) — nunca spawne um .test.
func ehBinarioDeTeste(binPath string) bool {
	base := filepath.Base(binPath)
	return strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe")
}

// spawnServe inicia o proxy como subprocesso desacoplado (herda stdout/stderr).
func spawnServe(binPath string, flags []string) error {
	if ehBinarioDeTeste(binPath) {
		return fmt.Errorf("binario de teste nao pode ser spawnado como proxy: %s", binPath)
	}
	cmd := exec.Command(binPath, flags...)
	// Desacoplado de verdade: nova sessão (sem terminal de controle) e
	// stdin nil — o filho sobrevive ao pai (setup/start) e a qualquer
	// fechamento de terminal. Stdout/stderr vão para um arquivo de log
	// próprio, nunca para o pipe do pai (pipe fechado = SIGPIPE = proxy
	// morto na primeira chamada). O proxy só morre com SIGINT/SIGTERM.
	// Setsid é Unix; este binário é distribuído para linux/darwin.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin = nil
	if logFile, err := os.OpenFile("contextgraph-proxy.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		defer logFile.Close()
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	cmd.Env = os.Environ()
	return cmd.Start()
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
	if code := runTeardownOpenCodeE(args); code != 0 {
		os.Exit(code)
	}
}

// runTeardownOpenCodeE é o corpo de runTeardownOpenCode retornando o código
// de saída (testabilidade).
func runTeardownOpenCodeE(args []string) int {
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
		return 0
	}

	result, err := opencode.Teardown(pName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		return 1
	}

	fmt.Println()
	fmt.Println(result.Message)
	if result.RollbackHint != "" {
		fmt.Println(result.RollbackHint)
	}
	return 0
}
