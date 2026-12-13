// Command contextgraph é o binário único do proxy ContextGraph (Parte 1).
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "init":
		runInit(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "setup-opencode":
		runSetupOpenCode(os.Args[2:])
	case "teardown-opencode":
		runTeardownOpenCode(os.Args[2:])
	case "start":
		runStart(os.Args[2:])
	case "status":
		runStatus(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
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
