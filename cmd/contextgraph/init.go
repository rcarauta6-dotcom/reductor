package main

import (
	"flag"
	"fmt"
	"os"

	"contextgraph/internal/config"
)

// runInit implementa `contextgraph init` (RF-09): gera config.yaml de exemplo.
func runInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	out := fs.String("o", "config.yaml", "caminho do arquivo de config gerado")
	fs.Parse(args)

	cfg := config.Default()
	data := cfg.ToYAML()
	if err := os.WriteFile(*out, data, 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "erro ao escrever %q: %v\n", *out, err)
		os.Exit(1)
	}
	fmt.Printf("config escrita em %s\n", *out)
	fmt.Println("Próximos passos: edite as chaves/URL e rode 'contextgraph serve'.")
}
