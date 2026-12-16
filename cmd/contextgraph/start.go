package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"contextgraph/internal/config"
	"contextgraph/internal/opencode"
)

// runStart exibe o menu interativo de integracao e executa o caminho escolhido.
func runStart(args []string) {
	fs := flag.NewFlagSet("start", flag.ExitOnError)
	cfgPath := fs.String("c", "config.yaml", "caminho da config do ContextGraph")
	silent := fs.Bool("s", false, "modo silencioso: usa opencode se configurado, senao reversa")
	forceOC := fs.Bool("oc", false, "forca integracao com OpenCode")
	forceRev := fs.Bool("rev", false, "forca fluxo reversa")
	fs.Parse(args)

	cp := *cfgPath

	// Detecta se config.yaml existe; se nao, sugere rodar 'init' primeiro.
	cfgExists := true
	if _, statErr := os.Stat(cp); os.IsNotExist(statErr) {
		cfgExists = false
	}

	pg, loadErr := config.Load(cp)
	if loadErr != nil {
		pg = config.Default()
	}

	proxyBase := "http://" + pg.Listen + "/v1"

	result, setupErr := opencode.Setup(proxyBase, "", "")

	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════╗")
	fmt.Println("║       ContextGraph — Menu de Integracao  ║")
	fmt.Println("╠══════════════════════════════════════════╣")
	fmt.Printf("║  Proxy         : %-25s ║\n", pg.Listen)
	fmt.Printf("║  Provedor      : %-25s ║\n", pg.Provider)
	fmt.Printf("║  base_url proxy: %-25s ║\n", proxyBase)
	fmt.Println("╚══════════════════════════════════════════╝")
	fmt.Println()

	if !cfgExists {
		fmt.Println("  ⚠  Nenhum arquivo de config encontrado.")
		fmt.Printf("  Dica: rode './bin/contextgraph init' para criar %s\n", cp)
		fmt.Println()
	} else if result != nil && setupErr == nil && result.Modified {
		fmt.Println("  ✅ OpenCode ja esta configurado para usar este proxy.")
		fmt.Println()
	}

	switch {
	case *forceOC:
		runStartOpenCodeE(cp, nil)
	case *forceRev:
		runStartReversa(cp)
	case *silent:
		if setupErr == nil && result != nil && result.Modified {
			fmt.Println("[silent] integracao opencode detectada; iniciando proxy...")
			runServe([]string{"-c", cp})
			return
		}
		fmt.Println("[silent] nenhuma integracao opencode encontrada; usando reversa.")
		fmt.Println("Dica: digite 'reversa' nesta sessao para iniciar o fluxo reversa.")
		return
	default:
		printStatusLine(pg.Listen)
		fmt.Println()
		fmt.Println("Escolha a integracao para esta sessao:")
		fmt.Println()
		fmt.Println("  [1] OpenCode  — configura automaticamente o OpenCode para rotear pelo proxy")
		fmt.Println("  [2] Reversa   — continua no fluxo de engenharia reversa (documentacao/specs)")
		fmt.Println("  [3] Apenas status — mostra o estado atual das integroes")
		fmt.Println("  [4] Iniciar proxy agora — roda 'contextgraph serve' sem configuracao")
		fmt.Println("  [0] Sair      — encerra sem fazer nada")
		fmt.Print("\nOpcao: ")

		reader := bufio.NewReader(os.Stdin)
		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		n, err := strconv.Atoi(line)
		if err != nil {
			n = -1
		}

		switch n {
		case 1:
			runStartOpenCodeE(cp, nil)
		case 2:
			runStartReversa(cp)
		case 3:
			printStatusLine(pg.Listen)
		case 4:
			runServe([]string{"-c", cp})
		case 0:
			fmt.Println("ate!")
		default:
			fmt.Println("opcao invalida.")
		}
	}
}

func runStartOpenCode(cfgPath string) {
	runStartOpenCodeE(cfgPath, nil)
}

// runStartOpenCodeE é o corpo de runStartOpenCode retornando o código de
// saída. startProxy, quando não-nil, substitui o spawn do subprocesso do
// proxy (testes) — substitui o spawnServe real direto (não passa pelos
// wrappers runSetupOpenCode/runSetupOpenCodeE, evitando os.Exit).
func runStartOpenCodeE(cfgPath string, startProxy func(binPath string, flags []string, cfgPath string) error) int {
	fmt.Println("\n>>> Integracao OpenCode")
	fmt.Println("Vamos configurar o OpenCode para usar o proxy ContextGraph.")

	// Verifica se config.yaml existe; se nao, gera automaticamente (sem pergunta).
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		fmt.Printf("\n  ⚠  %s nao encontrado. Gerando...\n", cfgPath)
		runInit([]string{"-o", cfgPath})
		fmt.Println()
	}

	cfgPathOC, err := opencode.DetectConfigPath()
	var providerNames []string
	if err == nil {
		data, readErr := os.ReadFile(cfgPathOC)
		if readErr == nil {
			providerNames = extractProviderNames(data)
		}
	}

	if len(providerNames) > 0 {
		fmt.Println("Provedores encontrados no OpenCode:")
		for i, name := range providerNames {
			fmt.Printf("  %d) %s\n", i+1, name)
		}
		fmt.Printf("  %d) Outro...\n", len(providerNames)+1)
		fmt.Print("\nQual provedor deseja integrar? ")

		reader := bufio.NewReader(os.Stdin)
		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		idx, parseErr := strconv.Atoi(line)
		if parseErr == nil && idx >= 1 && idx <= len(providerNames) {
			selected := providerNames[idx-1]
			if selected != "" {
				return runSetupOpenCodeESpawn([]string{"-p", selected, "-c", cfgPath}, startProxy)
			}
		}
		if len(providerNames) > 0 {
			fmt.Printf("Usando provedor padrao: %s\n", providerNames[0])
			return runSetupOpenCodeESpawn([]string{"-p", providerNames[0], "-c", cfgPath}, startProxy)
		}
	}

	return runSetupOpenCodeESpawn([]string{"-c", cfgPath}, startProxy)
}

// runSetupOpenCodeESpawn delega para runSetupOpenCodeE com o spawn do proxy
// forçado (equivale ao --start): quando startProxy é nil usa o spawnServe
// real (binário real); quando não-nil (testes) usa o substituto injetado.
func runSetupOpenCodeESpawn(args []string, startProxy func(binPath string, flags []string, cfgPath string) error) int {
	sp := startProxy
	if sp == nil {
		sp = func(binPath string, flags []string, _ string) error { return spawnServe(binPath, flags) }
	}
	return runSetupOpenCodeE(append(args, "--start"), sp)
}

func runStartReversa(cfgPath string) {
	fmt.Println("\n>>> Integracao Reversa")
	fmt.Printf("Projeto carregado a partir de: %s\n", cfgPath)
	fmt.Println()
	fmt.Println("O fluxo reversa esta ativo. Use os comandos abaixo:")
	fmt.Println()
	fmt.Println("  reversa          — iniciar analise de engenharia reversa")
	fmt.Println("  reversa-new      — criar PRD e specs para projeto novo")
	fmt.Println("  reversa-forward  — continuar codando a partir das specs")
	fmt.Println("  reversa-migrate  — planejar migracao de sistema legado")
	fmt.Println()
	fmt.Println("Dica: voce tambem pode rodar './bin/contextgraph serve' em outro terminal")
	fmt.Println("      enquanto trabalha com o reversa.")
}

func printStatusLine(listen string) {
	proxyBase := "http://" + listen + "/v1"
	configured, provider, msg := opencode.Status(proxyBase)
	prefix := "  ❌"
	if configured {
		prefix = "  ✅"
	}
	fmt.Println(prefix, msg)
	if configured && provider != "" {
		fmt.Printf("  provedor integrado: %s\n", provider)
		fmt.Println("  para desconectar: contextgraph teardown-opencode")
	}
	fmt.Println()

	fmt.Print("Verificando proxy... ")
	if checkHealth(listen) {
		fmt.Println("✅ Proxy responder em http://" + listen)
	} else {
		fmt.Println("❌ Proxy não responde. Inicie com: ./bin/contextgraph serve")
	}
}

func checkHealth(listen string) bool {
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

func extractProviderNames(data []byte) []string {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	provRaw, ok := raw["provider"]
	if !ok {
		return nil
	}
	var providers map[string]json.RawMessage
	if err := json.Unmarshal(provRaw, &providers); err != nil {
		return nil
	}
	names := make([]string, 0, len(providers))
	for k := range providers {
		names = append(names, k)
	}
	return names
}
