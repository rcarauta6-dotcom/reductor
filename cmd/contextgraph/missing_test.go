package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunStartOpenCodeDiretoSemProvedores(t *testing.T) {
	// Wrapper runStartOpenCode (0% -> coberto) sem provedores detectáveis:
	// cai no spawn final com stub (nunca o spawn real).
	opencodeTempHome(t, `{"provider":{}}`)
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	// runStartOpenCode -> runStartOpenCodeE(nil) -> runSetupOpenCodeESpawn(nil)
	// -> spawnServe real: com guarda .test apenas avisa (código 0, sem fork).
	// Pais: os.Args[0] do binário de teste termina em .test -> guarda ativa.
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	runStartOpenCode(cfg)
}

func TestRunStartOpenCodeEDiretoComProvedor(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	defer stdinPipe(t, "1\n")()
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	code := runStartOpenCodeE(filepath.Join(t.TempDir(), "config.yaml"), spawnServeNaoReal)
	if code != 0 {
		t.Errorf("com provedor+stub: código %d (quer 0)", code)
	}
}

func TestRunStartOpenCodeEConfigGeradaAutomaticamente(t *testing.T) {
	opencodeTempHome(t, `{"provider":{}}`)
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	// cfg não existe -> runStartOpenCodeE gera via runInit; sem provedores
	// -> setup E devolve 1 (SelectDefaultProvider vazio).
	code := runStartOpenCodeE(cfg, spawnServeNaoReal)
	if code != 1 {
		t.Errorf("sem provedor válido: código %d (quer 1)", code)
	}
	if _, err := os.Stat(cfg); err != nil {
		t.Errorf("config.yaml deveria ter sido gerada: %v", err)
	}
}

func TestRunStartSilentIntegrado(t *testing.T) {
	// -s com integração marcada: setupErr==nil && result.Modified ->
	// chama runServe (porta ocupada -> sai 1 via wrapper? não: runServe
	// chama os.Exit em erro). Para não matar o runner, ocupamos a porta...
	// na verdade runServeE(ocupada) devolve 1 e runServe faz os.Exit(1):
	// matar o processo de teste. NÃO exercitamos esse ramo aqui; cobrimos
	// o ramo nao-integrado abaixo (já coberto) e o -oc direto.
	_ = strings.NewReader
}
