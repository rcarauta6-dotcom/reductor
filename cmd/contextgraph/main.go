// Command contextgraph é o binário único do proxy ContextGraph (Parte 1).
package main

import (
	"fmt"
	"os"
)

func main() {
	os.Exit(runCLI(os.Args))
}

// runCLI despacha argv[1] para o subcomando e devolve o código de saída
// (2 em uso/comando desconhecido, conforme o contrato atual do main).
func runCLI(argv []string) int {
	if len(argv) < 2 {
		usage()
		return 2
	}
	switch argv[1] {
	case "init":
		runInit(argv[2:])
	case "serve":
		runServe(argv[2:])
	case "setup-opencode":
		runSetupOpenCode(argv[2:])
	case "teardown-opencode":
		runTeardownOpenCode(argv[2:])
	case "start":
		runStart(argv[2:])
	case "status":
		runStatus(argv[2:])
	case "version", "--version", "-v":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %q\n", argv[1])
		usage()
		return 2
	}
	return 0
}

func usage() {
	fmt.Fprintln(os.Stderr, "uso: contextgraph <comando> [flags]")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "comandos:")
	fmt.Fprintln(os.Stderr, "  init            gera config.yaml de exemplo")
	fmt.Fprintln(os.Stderr, "  serve           inicia o proxy OpenAI-compatível")
	fmt.Fprintln(os.Stderr, "  start           menu interativo de integração (OpenCode / Reversa)")
	fmt.Fprintln(os.Stderr, "  setup-opencode  configura o OpenCode para rotear pelo proxy")
	fmt.Fprintln(os.Stderr, "  teardown-opencode remove a integração com o OpenCode")
	fmt.Fprintln(os.Stderr, "  status          mostra o estado atual da integração e proxy")
	fmt.Fprintln(os.Stderr, "  version         mostra a versão do binário (injetada no build)")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "variantes rapidas:")
	fmt.Fprintln(os.Stderr, "  start -oc       forca integracao OpenCode")
	fmt.Fprintln(os.Stderr, "  start -rev      forca fluxo Reversa")
	fmt.Fprintln(os.Stderr, "  start -s        modo silencioso (detecta e continua)")
}
