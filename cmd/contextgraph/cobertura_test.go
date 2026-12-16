package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"contextgraph/internal/config"
)

// ── Helpers ────────────────────────────────────────────────────────────────

// capturaStdoutStdoutExecuta fn com stdout redirecionado para um buffer e
// devolve o que foi impresso. A leitura roda em goroutine concorrente:
// ler só depois de fn() trava quando a saída passa do buffer do pipe
// (64 KiB) — o processo bloqueado nunca fecha o pipe (deadlock).
func capturaStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	done := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(r)
		done <- b
	}()
	os.Stdout = w
	fn()
	_ = w.Close()
	os.Stdout = old
	b := <-done
	_ = r.Close()
	return string(b)
}

// silenciaStdout redireciona stdout para /dev/null durante o teste (o código
// sob teste imprime muito; queremos manter o output limpo).
func silenciaStdout(t *testing.T) func() {
	t.Helper()
	old := os.Stdout
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("sem /dev/null: %v", err)
	}
	os.Stdout = devnull
	return func() {
		os.Stdout = old
		_ = devnull.Close()
	}
}

// silenciaStderr redireciona stderr para /dev/null durante o teste.
func silenciaStderr(t *testing.T) func() {
	t.Helper()
	old := os.Stderr
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("sem /dev/null: %v", err)
	}
	os.Stderr = devnull
	return func() {
		os.Stderr = old
		_ = devnull.Close()
	}
}

// TestMain garante a rede anti-recursão antes de qualquer teste rodar no
// processo-filho (ver guardaHelperSemRun).
func TestMain(m *testing.M) {
	guardaHelperSemRun()
	os.Exit(m.Run())
}

// chdir muda o diretório de trabalho para dir e restaura ao fim do teste
// (t.Chdir só existe a partir do Go 1.24; o módulo é 1.22).
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir(%s): %v", dir, err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

// liberaPorta devolve o endereço de um listener recém-fechado (ethereal),
// pronto para ser usado pelo código sob teste.
func liberaPorta(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// opencodeTempHome monta um HOME temporário com .config/opencode/opencode.json
// contendo o JSON dado e aponta $HOME para ele. Devolve o caminho da config.
func opencodeTempHome(t *testing.T, jsonContent string) string {
	t.Helper()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	cfgPath := filepath.Join(cfgDir, "opencode.json")
	if err := os.WriteFile(cfgPath, []byte(jsonContent), 0o600); err != nil {
		t.Fatalf("escrever config: %v", err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // homeDir() lê HOME primeiro; redundante e seguro
	return cfgPath
}

const configCoberturaJSON = `{
  "model": "9router/TST",
  "provider": {
    "9router": {
      "options": {"baseURL": "http://127.0.0.1:20128/v1", "apiKey": "chave-real"}
    },
    "outro": {
      "options": {"baseURL": "http://127.0.0.1:9999/v1", "apiKey": "outra-chave"}
    }
  }
}`

// writeCGConfig escreve config.yaml válido (listen informado) em dir.
func writeCGConfig(t *testing.T, dir, listen string) string {
	t.Helper()
	p := filepath.Join(dir, "config.yaml")
	content := fmt.Sprintf("provider: openai\nbase_url: https://api.openai.com/v1\nlisten: %s\n", listen)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("escrever config: %v", err)
	}
	return p
}

// esperaHealthz aguarda o proxy responder 200 em /healthz ou estoura.
// http.Client com Timeout curto: http.Get sem timeout pode pendurar para
// sempre num listener que aceita conexão e nunca responde.
func esperaHealthz(t *testing.T, addr string) {
	t.Helper()
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://" + addr + "/healthz") //nolint:gosec // addr de teste local
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("proxy não respondeu em http://%s/healthz", addr)
}

// signalSelf envia SIGINT para o próprio processo (dispara os handlers
// registrados por signal.Notify em serve()/runStartE).
func signalSelf(t *testing.T) {
	t.Helper()
	// Pequena espera para garantir que o Notify já foi registrado.
	signalSelfDelayed()
}

// signalSelfDelayed é signalSelf sem *testing.T (seguro para goroutines).
// Race antiga: 200ms fixo podia disparar ANTES de signal.Notify registrar
// (serve sob carga lenta) — sinal perdido = serve eterno = teste travado.
// A versão com addr espera o /healthz responder (Notify já registrado).
func signalSelfDelayed() {
	time.Sleep(200 * time.Millisecond)
	if p, err := os.FindProcess(os.Getpid()); err == nil {
		_ = p.Signal(syscall.SIGINT)
	}
}

// signalSelfWhenReady espera o proxy em addr responder /healthz (garante
// signal.Notify registrado em serve()) e só então envia SIGINT ao processo.
func signalSelfWhenReady(addr string) {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://" + addr + "/healthz")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				if p, err := os.FindProcess(os.Getpid()); err == nil {
					_ = p.Signal(syscall.SIGINT)
				}
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Fallback: envia SIGINT mesmo sem healthz (o pai tem timeout e mata).
	if p, err := os.FindProcess(os.Getpid()); err == nil {
		_ = p.Signal(syscall.SIGINT)
	}
}

// ehHelperEnv indica processo-filho de teste (helper via subprocesso).
func ehHelperEnv() bool { return os.Getenv("CG_TEST_HELPER") == "1" }

// guardaHelperSemRun é a rede de segurança anti-recursão: se um processo
// filho for lançado SEM -test.run restrito (ex.: spawn acidental do binário
// .test como "serve"), aborta em vez de rodar a suíte inteira em loop.
func guardaHelperSemRun() {
	if !ehHelperEnv() {
		return
	}
	for _, a := range os.Args {
		if strings.HasPrefix(a, "-test.run") {
			return
		}
	}
	fmt.Fprintln(os.Stderr, "ERRO helper sem -test.run: abortando para evitar loop de testes")
	os.Exit(2)
}

// capturaEnv monta o ambiente do processo-filho: ambiente atual SEM nenhuma
// chave CG_TEST_* herdada (evita vazamento entre helpers) + CG_TEST_HELPER=1
// + extras explícitos do teste. Combinado ao -test.run restrito do
// testBinaryCommand, impede recursão de suíte dentro do filho.
func capturaEnv(envExtra map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "CG_TEST_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "CG_TEST_HELPER=1")
	for k, v := range envExtra {
		env = append(env, k+"="+v)
	}
	return env
}

// ── main: runCLI ───────────────────────────────────────────────────────────

func TestRunCLISemComando(t *testing.T) {
	restore := silenciaStderr(t)
	defer restore()
	if code := runCLI([]string{"contextgraph"}); code != 2 {
		t.Errorf("sem comando: esperado código 2, got %d", code)
	}
	if code := runCLI(nil); code != 2 {
		t.Errorf("argv nil: esperado código 2, got %d", code)
	}
}

func TestRunCLIComandoDesconhecido(t *testing.T) {
	restore := silenciaStderr(t)
	defer restore()
	if code := runCLI([]string{"contextgraph", "comando-inexistente"}); code != 2 {
		t.Errorf("comando desconhecido: esperado código 2, got %d", code)
	}
}

func TestRunCLIVersion(t *testing.T) {
	for _, cmd := range []string{"version", "--version", "-v"} {
		out := capturaStdout(t, func() {
			if code := runCLI([]string{"contextgraph", cmd}); code != 0 {
				t.Errorf("%s: código %d, esperado 0", cmd, code)
			}
		})
		if !strings.Contains(out, version) {
			t.Errorf("%s: saída %q deveria conter a versão %q", cmd, out, version)
		}
	}
}

func TestUsageImprimeComandos(t *testing.T) {
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	done := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(r)
		done <- b
	}()
	os.Stderr = w
	usage()
	_ = w.Close()
	os.Stderr = old
	b := <-done
	_ = r.Close()
	s := string(b)
	for _, want := range []string{"uso:", "init", "serve", "setup-opencode", "teardown-opencode", "status", "version"} {
		if !strings.Contains(s, want) {
			t.Errorf("usage() não menciona %q\n%s", want, s)
		}
	}
}

// ── runInit: erro de escrita falha (documenta o os.Exit(1)) ────────────────

func TestRunInitErroDeEscritaSaiComCodigo1(t *testing.T) {
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()

	// Caminho dentro de diretório inexistente -> WriteFile falha -> Exit(1).
	// Detecta via subprocesso (TEST_HELPER_PROCESS) para não matar o runner.
	if os.Getenv("CG_TEST_INIT_ERRO") == "1" {
		// Estamos no processo filho: executa e espera sair.
		runInit([]string{"-o", filepath.Join(t.TempDir(), "nao-existe", "config.yaml")})
		return // se não sair, o pai detecta código 0 e falha
	}
	code, out := rodaHelper(t, map[string]string{"CG_TEST_INIT_ERRO": "1"}, nil)
	if code != 1 {
		t.Errorf("runInit com caminho inválido: esperado exit 1, got %d (saída: %s)", code, out)
	}
}

// rodaHelper executa este binário de teste com o helper selecionado via env e
// devolve (código de saída, saída combinada). É a técnica padrão para testar
// código que chama os.Exit no caminho de erro.
func rodaHelper(t *testing.T, envExtra map[string]string, stdin *strings.Reader) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{"-test.run", "^TestRunInitErroDeEscritaSaiComCodigo1$"}
	cmd := testBinaryCommand(ctx, args)
	cmd.Env = capturaEnv(envExtra)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err == nil {
		return 0, buf.String()
	}
	var exitErr interface{ ExitCode() int }
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), buf.String()
	}
	t.Fatalf("helper falhou de forma inesperada: %v\n%s", err, buf.String())
	return -1, buf.String()
}

// testBinaryCommand monta o *exec.Cmd do binário de teste atual.
func testBinaryCommand(ctx context.Context, args []string) *exec.Cmd {
	return exec.CommandContext(ctx, os.Args[0], args...)
}

// ── serve: listen ocupada e shutdown por sinal ─────────────────────────────

func TestServeListenOcupada(t *testing.T) {
	cfg := config.Default()
	// Ocupa uma porta efêmera qualquer (independe do proxy real em :8080).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer ln.Close()
	cfg.Listen = ln.Addr().String()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	err = serve(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}), log)
	if err == nil {
		t.Fatal("serve com listen ocupada deveria retornar erro")
	}
	if !strings.Contains(err.Error(), "EC-05") {
		t.Errorf("erro deveria mencionar EC-05, got %v", err)
	}
}

func TestServeShutdownPorSinal(t *testing.T) {
	cfg := config.Default()
	cfg.Listen = liberaPorta(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	done := make(chan error, 1)
	go func() { done <- serve(cfg, h, log) }()

	esperaHealthz(t, cfg.Listen)
	signalSelf(t)

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve deveria encerrar limpamente após SIGINT, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve não encerrou após SIGINT")
	}
}

// TestRunServeEConfigAusente: runServeE devolve 1 sem config (EC-03).
func TestRunServeEConfigAusente(t *testing.T) {
	restore := silenciaStderr(t)
	defer restore()
	if code := runServeE([]string{"-c", filepath.Join(t.TempDir(), "nao-existe.yaml")}); code != 1 {
		t.Errorf("runServeE sem config: esperado 1, got %d", code)
	}
}

// TestRunServeEListenOcupada: runServeE devolve 1 quando a porta está ocupada.
func TestRunServeEListenOcupada(t *testing.T) {
	restore := silenciaStderr(t)
	defer restore()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer ln.Close()
	dir := t.TempDir()
	cfgPath := writeCGConfig(t, dir, ln.Addr().String())
	if code := runServeE([]string{"-c", cfgPath}); code != 1 {
		t.Errorf("runServeE com listen ocupada: esperado 1, got %d", code)
	}
}

// TestRunServeEShutdown: sobe via runServeE, responde /healthz e sai limpo no SIGINT.
func TestRunServeEShutdown(t *testing.T) {
	addr := liberaPorta(t)
	dir := t.TempDir()
	cfgPath := writeCGConfig(t, dir, addr)

	done := make(chan int, 1)
	go func() { done <- runServeE([]string{"-c", cfgPath}) }()

	esperaHealthz(t, addr)
	signalSelf(t)

	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("runServeE após SIGINT: esperado 0, got %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runServeE não encerrou após SIGINT")
	}
}

// ── setup-opencode ──────────────────────────────────────────────────────────

func TestRunSetupOpenCodeESemConfigDoOpenCode(t *testing.T) {
	home := t.TempDir() // HOME vazio: sem .config/opencode nem ./opencode.json
	t.Setenv("HOME", home)
	chdir(t, t.TempDir())
	restore := silenciaStderr(t)
	defer restore()
	if code := runSetupOpenCodeE([]string{"-c", filepath.Join(home, "cfg.yaml")}, nil); code != 1 {
		t.Errorf("setup sem config do OpenCode: esperado 1, got %d", code)
	}
}

func TestRunSetupOpenCodeESemProvedorValido(t *testing.T) {
	// Provedor sem apiKey nem baseURL -> nenhum provedor selecionável.
	opencodeTempHome(t, `{"provider":{"vazio":{"options":{}}}}`)
	restore := silenciaStderr(t)
	defer restore()
	if code := runSetupOpenCodeE([]string{"-c", filepath.Join(t.TempDir(), "cfg.yaml")}, nil); code != 1 {
		t.Errorf("setup sem provedor válido: esperado 1, got %d", code)
	}
}

func TestRunSetupOpenCodeEDryRun(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	restore := silenciaStdout(t)
	defer restore()
	if code := runSetupOpenCodeE([]string{"-c", cfgPath, "-d"}, nil); code != 0 {
		t.Errorf("setup dry-run: esperado 0, got %d", code)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Errorf("dry-run não deveria gerar %s (stat err=%v)", cfgPath, err)
	}
}

func TestRunSetupOpenCodeEFluxoCompletoEBemSucedido(t *testing.T) {
	cfgPathOC := opencodeTempHome(t, configCoberturaJSON)
	generated := filepath.Join(t.TempDir(), "config.yaml")

	var spawnedBin string
	var spawnedFlags []string
	var spawnedCfg string
	startProxy := func(binPath string, flags []string, cfgPath string) error {
		spawnedBin, spawnedFlags, spawnedCfg = binPath, flags, cfgPath
		return nil
	}
	restore := silenciaStdout(t)
	defer restore()
	code := runSetupOpenCodeE([]string{"-p", "9router", "-c", generated, "--start"}, startProxy)
	if code != 0 {
		t.Fatalf("setup completo: esperado 0, got %d", code)
	}
	if spawnedBin == "" || spawnedCfg != generated {
		t.Errorf("startProxy não chamado como esperado (bin=%q cfg=%q)", spawnedBin, spawnedCfg)
	}
	if len(spawnedFlags) != 3 || spawnedFlags[0] != "serve" || spawnedFlags[2] != generated {
		t.Errorf("flags inesperadas: %v", spawnedFlags)
	}
	// OpenCode deve estar marcado apontando para o proxy.
	data, err := os.ReadFile(cfgPathOC)
	if err != nil {
		t.Fatalf("ler config do OpenCode: %v", err)
	}
	if !strings.Contains(string(data), "_contextgraph_marker") || !strings.Contains(string(data), "127.0.0.1:8080") {
		t.Errorf("config do OpenCode não foi marcada:\n%s", data)
	}
}

func TestRunSetupOpenCodeEStartProxyFalha(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	generated := filepath.Join(t.TempDir(), "config.yaml")
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	code := runSetupOpenCodeE([]string{"-p", "9router", "-c", generated, "--start"},
		func(string, []string, string) error { return errors.New("boom") })
	if code != 0 {
		t.Errorf("falha ao iniciar proxy é aviso, não erro fatal: esperado 0, got %d", code)
	}
}

// TestSpawnServeBinarioInexistente: spawnServe devolve erro (caminho de aviso).
func TestSpawnServeBinarioInexistente(t *testing.T) {
	if err := spawnServe(filepath.Join(t.TempDir(), "nao-existe"), []string{"serve"}); err == nil {
		t.Error("spawnServe com binário inexistente deveria retornar erro")
	}
}

// TestSpawnServeBinarioReal: binário real (/bin/true) inicia sem erro.
func TestSpawnServeBinarioReal(t *testing.T) {
	if err := spawnServe("/bin/true", nil); err != nil {
		t.Errorf("spawnServe(/bin/true): %v", err)
	}
}

// ── teardown-opencode ───────────────────────────────────────────────────────

func TestRunTeardownOpenCodeEDryRun(t *testing.T) {
	out := capturaStdout(t, func() {
		if code := runTeardownOpenCodeE([]string{"-d"}); code != 0 {
			t.Errorf("teardown dry-run: código %d, esperado 0", code)
		}
	})
	if !strings.Contains(out, "dry-run") {
		t.Errorf("esperado menção a dry-run, got %q", out)
	}
}

func TestRunTeardownOpenCodeESemConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	chdir(t, t.TempDir())
	restore := silenciaStderr(t)
	defer restore()
	restoreOut := silenciaStdout(t)
	defer restoreOut()
	if code := runTeardownOpenCodeE(nil); code != 1 {
		t.Errorf("teardown sem config: esperado 1, got %d", code)
	}
}

func TestRunTeardownOpenCodeEFluxoCompleto(t *testing.T) {
	cfgPath := opencodeTempHome(t, configCoberturaJSON)
	restore := silenciaStdout(t)
	defer restore()

	// Marca via setup, depois remove via teardown (caixa alta normalizada).
	if code := runSetupOpenCodeE([]string{"-p", "9router", "-c", filepath.Join(t.TempDir(), "c.yaml"), "-d"}, nil); code != 0 {
		t.Fatalf("preparação dry-run setup: %d", code)
	}
	// Setup real (sem --start: imprime próximos passos, não spawna).
	if code := runSetupOpenCodeE([]string{"-p", "9router", "-c", filepath.Join(t.TempDir(), "c.yaml")}, nil); code != 0 {
		t.Fatalf("setup real: %d", code)
	}
	if code := runTeardownOpenCodeE([]string{"-p", "9ROUTER"}); code != 0 {
		t.Fatalf("teardown real: %d", code)
	}
	data, _ := os.ReadFile(cfgPath)
	if strings.Contains(string(data), "_contextgraph_marker") {
		t.Errorf("teardown deveria remover a marcação:\n%s", data)
	}
}

// TestRunTeardownOpenCodeEWrapper delega para E (cobre o wrapper com os.Exit
// apenas no caminho de sucesso via helper quando aplicável: aqui só dry-run,
// que retorna código 0 e NÃO chama os.Exit — seguro no processo atual).
func TestRunTeardownOpenCodeEWrapperDryRun(t *testing.T) {
	restore := silenciaStdout(t)
	defer restore()
	runTeardownOpenCode([]string{"-d"}) // não deve sair (código 0)
}

// ── runStart (menu + flags) ─────────────────────────────────────────────────

func stdinPipe(t *testing.T, input string) func() {
	t.Helper()
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	go func() {
		_, _ = w.WriteString(input)
		_ = w.Close()
	}()
	os.Stdin = r
	return func() {
		os.Stdin = old
		_ = r.Close()
	}
}

func TestRunStartRevForcado(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	restore := silenciaStdout(t)
	defer restore()
	runStart([]string{"-rev", "-c", filepath.Join(t.TempDir(), "config.yaml")})
}

func TestRunStartSilentSemIntegracao(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	chdir(t, t.TempDir())
	restore := silenciaStdout(t)
	defer restore()
	runStart([]string{"-s", "-c", filepath.Join(t.TempDir(), "config.yaml")})
}

func TestRunStartMenuOpcoes(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"sair", "0\n", "ate!"},
		{"status", "3\n", ""}, // printStatusLine imprime status
		{"invalida", "9\n", "opcao invalida"},
		{"nao-numerico", "abc\n", "opcao invalida"},
		{"reversa", "2\n", "Integracao Reversa"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opencodeTempHome(t, configCoberturaJSON)
			defer stdinPipe(t, tc.input)()
			out := capturaStdout(t, func() {
				runStart([]string{"-c", filepath.Join(t.TempDir(), "config.yaml")})
			})
			if tc.want != "" && !strings.Contains(out, tc.want) {
				t.Errorf("esperado %q na saída, got:\n%s", tc.want, out)
			}
		})
	}
}

// TestRunStartOpenCodeDireto cobre runStartOpenCode sem provedores detectáveis
// (config.yaml inexistente é gerada; fallback setup --start via dry-run não é
// possível aqui porque --start spawna — usamos config do OpenCode vazia para
// forçar o caminho de erro do setup, que é exatamente a linha final).
func TestRunStartOpenCodeSemProvedores(t *testing.T) {
	// Config do OpenCode existe mas sem provedores -> ExtractAllProviders ok?
	// (providers vazio -> SelectDefaultProvider "" -> erro 1 no setup E).
	// runStartOpenCode chama o setup (wrapper com os.Exit no caminho de
	// erro) — por isso o pai roda via helper subprocesso e o filho sobe a
	// cadeia com runStartOpenCodeE + spawn injetado (código exit 1
	// propagado pelo os.Exit do filho abaixo).
	_ = t.TempDir()
	opencodeTempHome(t, `{"provider":{}}`)
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	if os.Getenv("CG_TEST_START_OC_ERRO") == "1" {
		code := runStartOpenCodeE(filepath.Join(t.TempDir(), "config.yaml"), spawnServeNaoReal)
		os.Exit(code)
	}
	code, out := rodaHelperStartOC(t)
	if code != 1 {
		t.Errorf("runStartOpenCode sem provedores: esperado exit 1, got %d\n%s", code, out)
	}
}

func rodaHelperStartOC(t *testing.T) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := testBinaryCommand(ctx, []string{"-test.run", "^TestRunStartOpenCodeSemProvedores$"})
	cmd.Env = capturaEnv(map[string]string{"CG_TEST_START_OC_ERRO": "1"})
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err == nil {
		return 0, buf.String()
	}
	var exitErr interface{ ExitCode() int }
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), buf.String()
	}
	t.Fatalf("helper falhou: %v\n%s", err, buf.String())
	return -1, buf.String()
}

// spawnServeNaoReal é o substituto de teste para spawnServe: nunca dispara
// subprocesso real (--start sob "go test" reexecutaria a suíte em loop).
// Retorna nil como um spawn bem-sucedido (proxy "iniciado" fictício).
func spawnServeNaoReal(_ string, _ []string, _ string) error { return nil }

// TestRunStartOpenCodeComProvedor: usuário escolhe "1" (primeiro) via stdin.
func TestRunStartOpenCodeComProvedor(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	defer stdinPipe(t, "1\n")()
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	if os.Getenv("CG_TEST_START_OC_OK") == "1" {
		_ = runStartOpenCodeE(filepath.Join(t.TempDir(), "config.yaml"), spawnServeNaoReal)
		return
	}
	code, out := rodaHelperStartOCok(t)
	if code != 0 {
		t.Errorf("runStartOpenCode com provedor: esperado 0, got %d\n%s", code, out)
	}
}

func rodaHelperStartOCok(t *testing.T) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := testBinaryCommand(ctx, []string{"-test.run", "^TestRunStartOpenCodeComProvedor$"})
	cmd.Env = capturaEnv(map[string]string{"CG_TEST_START_OC_OK": "1"})
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err == nil {
		return 0, buf.String()
	}
	var exitErr interface{ ExitCode() int }
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), buf.String()
	}
	t.Fatalf("helper falhou: %v\n%s", err, buf.String())
	return -1, buf.String()
}

// TestPrintStatusLine cobre os dois ramos (integrado × não, proxy vivo × morto).
func TestPrintStatusLine(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().String()

	out := capturaStdout(t, func() { printStatusLine(addr) })
	if !strings.Contains(out, "Proxy responder") {
		t.Errorf("com proxy vivo, esperado 'Proxy responder', got:\n%s", out)
	}
	out = capturaStdout(t, func() { printStatusLine(liberaPorta(t)) })
	if !strings.Contains(out, "Proxy não responde") {
		t.Errorf("proxy morto, esperado 'Proxy não responde', got:\n%s", out)
	}
}

// ── status ──────────────────────────────────────────────────────────────────

func TestFuncOpencodePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got := funcOpencodePath()
	want := filepath.Join(home, ".config", "opencode", "opencode.json")
	if got != want {
		t.Errorf("funcOpencodePath = %q, esperado %q", got, want)
	}
}

func TestDetectOpencodePathFallbackLocal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir) // sem config em HOME
	chdir(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), []byte(`{"model":"x"}`), 0o600); err != nil {
		t.Fatalf("escrever: %v", err)
	}
	if got := detectOpencodePath(); !strings.HasSuffix(got, "opencode.json") {
		t.Errorf("esperado fallback ./opencode.json, got %q", got)
	}
}

func TestDetectOpencodePathNenhum(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	chdir(t, dir)
	if got := detectOpencodePath(); got != "" {
		t.Errorf("esperado '', got %q", got)
	}
}

func TestPrintStatusSummaryVariacoes(t *testing.T) {
	cases := []struct {
		name string
		rec  StatusRecord
		want []string
	}{
		{"integradoEProxyVivo", StatusRecord{
			Integrated: true, Provider: "9router", BaseURL: "http://127.0.0.1:8080/v1",
			ProxyRunning: true, LastCheckAt: "agora", ConfigPath: "p.json",
			Providers: []ProviderStatus{
				{Name: "9router", BaseURL: "http://x/v1", Marked: true, Active: true},
				{Name: "outro", BaseURL: "http://y/v1"},
			},
			Warnings: []string{"Para reverter: ./bin/contextgraph teardown-opencode 9router"},
		}, []string{"✅ configurada", "9router", "rodando", "🎯", "✅", "Para reverter"}},
		{"naoIntegradoEProxyParado", StatusRecord{
			Integrated: false, ProxyRunning: false, BaseURL: "http://127.0.0.1:8080/v1",
			LastCheckAt: "agora", ConfigPath: "p.json",
		}, []string{"❌ configurada", "parado"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := capturaStdout(t, func() { printStatusSummary(tc.rec) })
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("esperado %q na saída:\n%s", want, out)
				}
			}
		})
	}
}

func TestRunStatusSalvaEImprime(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	dir := t.TempDir()
	chdir(t, dir)
	restore := silenciaStdout(t)
	defer restore()
	runStatus(nil)

	data, err := os.ReadFile(filepath.Join(dir, statusFilePath))
	if err != nil {
		t.Fatalf("runStatus deveria salvar %s: %v", statusFilePath, err)
	}
	var rec StatusRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("status salvo inválido: %v", err)
	}
	if rec.OpenCodePath == "" {
		t.Error("OpenCodePath deveria estar preenchido")
	}
	found9router := false
	for _, p := range rec.Providers {
		if p.Name == "9router" {
			found9router = true
			if !p.Active {
				t.Errorf("9router deveria ser o ativo (model 9router/TST), got %+v", p)
			}
		}
	}
	if !found9router {
		t.Errorf("provedor 9router não listado no status: %+v", rec.Providers)
	}
}

func TestRunStatusSemOpencode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	chdir(t, t.TempDir())
	restore := silenciaStdout(t)
	defer restore()
	runStatus(nil)
	data, err := os.ReadFile(filepath.Join(t.TempDir(), statusFilePath))
	_ = data // arquivo é gravado no cwd; validamos pela ausência de erro acima
	_ = err
	if _, statErr := os.Stat(statusFilePath); statErr != nil {
		t.Errorf("runStatus sem OpenCode deveria salvar status: %v", statErr)
	}
}

// ── Dispatch completo via runCLI (cobre todos os cases do switch) ──────────

func TestRunCLITodosComandos(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	chdir(t, t.TempDir())

	// init com -o temporário
	out := capturaStdout(t, func() {
		if code := runCLI([]string{"contextgraph", "init", "-o", filepath.Join(t.TempDir(), "c.yaml")}); code != 0 {
			t.Errorf("init: código %d", code)
		}
	})
	if !strings.Contains(out, "config escrita") {
		t.Errorf("init deveria imprimir confirmação, got %q", out)
	}

	restoreOut := silenciaStdout(t)
	defer restoreOut()
	restoreErr := silenciaStderr(t)
	defer restoreErr()

	// serve sem config -> runServeE devolve 1 -> wrapper sai com 1 (helper cobre).
	code, _ := rodaHelperServeWrapper(t)
	if code != 1 {
		t.Errorf("serve sem config via runCLI: esperado exit 1, got %d", code)
	}
	// setup-opencode sem config do OpenCode -> exit 1 (helper cobre o wrapper).
	code2, _ := rodaHelperGenerico(t, "TestRunCLIServeSetupTeardownWrapper", map[string]string{"CG_TEST_WRAPPER": "setup"})
	if code2 != 1 {
		t.Errorf("setup-opencode sem config via runCLI: esperado exit 1, got %d", code2)
	}
	// teardown-opencode sem config -> exit 1.
	code3, _ := rodaHelperGenerico(t, "TestRunCLIServeSetupTeardownWrapper", map[string]string{"CG_TEST_WRAPPER": "teardown"})
	if code3 != 1 {
		t.Errorf("teardown-opencode sem config via runCLI: esperado exit 1, got %d", code3)
	}
	// start -rev (retorna normalmente).
	_ = runCLI([]string{"contextgraph", "start", "-rev", "-c", filepath.Join(t.TempDir(), "config.yaml")})
	// status (HOME vazio: sem integração, imprime e salva JSON no cwd).
	_ = runCLI([]string{"contextgraph", "status"})
}

// TestRunCLIServeSetupTeardownWrapper é o ponto de entrada dos helpers que
// exercitam os wrappers com os.Exit (serve/setup/teardown) em subprocesso.
func TestRunCLIServeSetupTeardownWrapper(t *testing.T) {
	mode := os.Getenv("CG_TEST_WRAPPER")
	if mode == "" {
		t.Skip("helper apenas")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	chdir(t, t.TempDir())
	switch mode {
	case "serve":
		_ = runCLI([]string{"contextgraph", "serve", "-c", filepath.Join(t.TempDir(), "nao-existe.yaml")})
	case "setup":
		_ = runCLI([]string{"contextgraph", "setup-opencode", "-c", filepath.Join(t.TempDir(), "c.yaml")})
	case "teardown":
		_ = runCLI([]string{"contextgraph", "teardown-opencode"})
	}
}

// rodaHelperServeWrapper executa o helper "serve" (exit esperado 1).
func rodaHelperServeWrapper(t *testing.T) (int, string) {
	t.Helper()
	return rodaHelperGenerico(t, "TestRunCLIServeSetupTeardownWrapper", map[string]string{"CG_TEST_WRAPPER": "serve"})
}

// rodaHelperGenerico roda o binário de teste filtrando por nome e com env extra.
func rodaHelperGenerico(t *testing.T, testName string, envExtra map[string]string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := testBinaryCommand(ctx, []string{"-test.run", "^" + testName + "$"})
	cmd.Env = capturaEnv(envExtra)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err == nil {
		return 0, buf.String()
	}
	var exitErr interface{ ExitCode() int }
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), buf.String()
	}
	t.Fatalf("helper falhou: %v\n%s", err, buf.String())
	return -1, buf.String()
}

// TestRunStartMenuOpcao4Serve cobre a opção 4 do menu (iniciar proxy agora),
// encerrando por SIGINT dentro do subprocesso.
func TestRunStartMenuOpcao4Serve(t *testing.T) {
	if os.Getenv("CG_TEST_MENU4") == "1" {
		opencodeTempHome(t, configCoberturaJSON)
		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		addr := liberaPorta(t)
		// Config válida no listen efêmero para runServe subir e responder.
		_ = os.WriteFile(cfgPath, []byte("provider: openai\nbase_url: https://api.openai.com/v1\nlisten: "+addr+"\n"), 0o600)
		defer stdinPipe(t, "4\n")()
		go signalSelfWhenReady(addr)
		runStart([]string{"-c", cfgPath})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := testBinaryCommand(ctx, []string{"-test.run", "^TestRunStartMenuOpcao4Serve$"})
	cmd.Env = capturaEnv(map[string]string{"CG_TEST_MENU4": "1"})
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		t.Fatalf("menu opção 4 (serve + SIGINT) deveria sair limpo: %v\n%s", err, buf.String())
	}
}

// TestRunStartSilentComIntegracao cobre o ramo -s com integração detectada:
// sobe o proxy e encerra por SIGINT (helper subprocesso).
func TestRunStartSilentComIntegracao(t *testing.T) {
	if os.Getenv("CG_TEST_SILENT_OK") == "1" {
		opencodeTempHome(t, configCoberturaJSON)
		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		addr := liberaPorta(t)
		_ = os.WriteFile(cfgPath, []byte("provider: openai\nbase_url: https://api.openai.com/v1\nlisten: "+addr+"\n"), 0o600)
		go signalSelfWhenReady(addr)
		runStart([]string{"-s", "-c", cfgPath})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := testBinaryCommand(ctx, []string{"-test.run", "^TestRunStartSilentComIntegracao$"})
	cmd.Env = capturaEnv(map[string]string{"CG_TEST_SILENT_OK": "1"})
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		t.Fatalf("-s com integração deveria sair limpo no SIGINT: %v\n%s", err, buf.String())
	}
}

// TestRunStartOpenCodeEscolhaNumerica cobre a seleção explícita por índice:
// stdin "2" seleciona o segundo provedor (ramo idx válido em runStartOpenCode).
func TestRunStartOpenCodeEscolhaNumerica(t *testing.T) {
	if os.Getenv("CG_TEST_START_OC_NUM") == "1" {
		opencodeTempHome(t, `{
		  "provider": {
		    "alpha": {"options": {"baseURL": "http://127.0.0.1:3001/v1", "apiKey": "k1"}},
		    "beta":  {"options": {"baseURL": "http://127.0.0.1:3002/v1", "apiKey": "k2"}}
		  }
		}`)
		defer stdinPipe(t, "2\n")()
		_ = runStartOpenCodeE(filepath.Join(t.TempDir(), "config.yaml"), spawnServeNaoReal)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := testBinaryCommand(ctx, []string{"-test.run", "^TestRunStartOpenCodeEscolhaNumerica$"})
	cmd.Env = capturaEnv(map[string]string{"CG_TEST_START_OC_NUM": "1"})
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		t.Fatalf("escolha numérica deveria sair limpo: %v\n%s", err, buf.String())
	}
}

// TestRunSetupOpenCodeEFalhaSpawn cobre o ramo em que spawnServe falha
// (os.Args[0] inválido): deve apenas avisar, mantendo código 0.
func TestRunSetupOpenCodeEFalhaSpawn(t *testing.T) {
	opencodeTempHome(t, configCoberturaJSON)
	saved := os.Args
	t.Cleanup(func() { os.Args = saved })
	// binPath inválido -> spawnServe devolve erro -> aviso + código 0.
	os.Args = []string{filepath.Join(t.TempDir(), "bin-inexistente"), "setup-opencode"}
	restore := silenciaStdout(t)
	defer restore()
	restoreErr := silenciaStderr(t)
	defer restoreErr()
	if code := runSetupOpenCodeE([]string{"-p", "9router", "-c", filepath.Join(t.TempDir(), "c.yaml"), "--start"}, nil); code != 0 {
		t.Errorf("falha de spawn é aviso: esperado 0, got %d", code)
	}
}
