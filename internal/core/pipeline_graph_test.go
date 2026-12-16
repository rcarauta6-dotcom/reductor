package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"contextgraph/internal/config"
	"contextgraph/internal/graph"
	"contextgraph/internal/metering"
)

func corpoGrafo(tokensRepetidos int) []byte {
	longo := strings.Repeat("contexto antigo relevante sobre sqlite grafo ", tokensRepetidos)
	raw := `{"model":"gpt-4o","messages":[` +
		`{"role":"system","content":"voce e o assistente"},` +
		`{"role":"user","content":"` + longo + `"},` +
		`{"role":"assistant","content":"resposta antiga"},` +
		`{"role":"user","content":"qual decisao sobre sqlite?"}` +
		`]}`
	return []byte(raw)
}

func repoComMemoria(t *testing.T) *graph.MemoriaRepo {
	t.Helper()
	r := graph.NovoMemoriaRepo()
	seed := []graph.No{
		{SessaoID: "proxy-local", Tipo: graph.Decisao, Payload: `{"texto":"sqlite grafo modernc sem cgo"}`},
		{SessaoID: "proxy-local", Tipo: graph.Erro, Payload: `{"texto":"proxy nao subia por porta ocupada"}`},
	}
	for _, n := range seed {
		if err := r.InserirNo(n); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestGrafoPipelineComprimeEEstaCongelado(t *testing.T) {
	repo := repoComMemoria(t)
	pol := metering.PoliticaDeCompressao{
		GatilhoPercentual: 1, // dispara fácil
		CaudaTurnos:       1,
		JanelaPorModelo:   map[string]int{"gpt-4o": 1000},
	}
	p := NovoGrafoPipeline(repo, pol, nil, config.Reduce{Enabled: true, KeepSystem: true})
	// ~30 repetições ≈ centenas de tokens; janela 1000 a 1% dispara fácil,
	// mas Medir usa tiktoken real — garantimos disparo com texto maior.
	raw := corpoGrafo(300)

	out, comprimiu, err := p.Executar(raw)
	if err != nil || !comprimiu {
		t.Fatalf("Executar = comprimiu=%v err=%v", comprimiu, err)
	}
	var body map[string]any
	if err := json.Unmarshal(out, &body); err != nil {
		t.Fatal(err)
	}
	msgs := body["messages"].([]any)
	// system sagrado + resumo projetado + cauda (último user)
	if len(msgs) < 3 {
		t.Fatalf("msgs = %d: %s", len(msgs), out)
	}
	texto := string(out)
	if !strings.Contains(texto, "voce e o assistente") {
		t.Error("system sagrado perdido")
	}
	if !strings.Contains(texto, "sqlite grafo modernc") {
		t.Error("projeção do grafo ausente")
	}
	if !strings.Contains(texto, "qual decisao sobre sqlite?") {
		t.Error("cauda recente perdida")
	}
	// histórico antigo substituído (não deve conter o texto longo repetido)
	if strings.Contains(texto, strings.Repeat("contexto antigo relevante", 20)) {
		t.Error("histórico antigo não foi substituído")
	}
	// marcador reversível + congelamento (mesma entrada -> mesmos bytes).
	// O marcador vive dentro do content da mensagem de resumo (deserializado).
	resumo := ""
	for _, m := range msgs {
		mm := m.(map[string]any)
		if c, _ := mm["content"].(string); strings.Contains(c, MarcadorPadrao) {
			resumo = c
		}
	}
	hash, ok := MarcadorValido(resumo)
	if !ok || hash == "" {
		t.Fatalf("marcador inválido: %q ok=%v resumo=%q", hash, ok, resumo)
	}
	out2, _, _ := p.Executar(raw)
	if string(out2) != string(out) {
		t.Error("congelamento violado: segunda execução diferiu")
	}
	// Transform (contrato Pipeline) devolve o mesmo comprimido, sem erro
	outT, err := p.Transform(context.Background(), raw)
	if err != nil || string(outT) != string(out) {
		t.Errorf("Transform = %v (quer bytes idênticos)", err)
	}
}

func TestGrafoPipelineNaoDisparaAbaixoDoGatilho(t *testing.T) {
	repo := repoComMemoria(t)
	pol := metering.PoliticaDeCompressao{
		GatilhoPercentual: 70,
		CaudaTurnos:       1,
		JanelaPorModelo:   map[string]int{"gpt-4o": 10_000_000},
	}
	p := NovoGrafoPipeline(repo, pol, nil, config.Reduce{Enabled: true})
	raw := corpoGrafo(5)
	out, comprimiu, err := p.Executar(raw)
	if err != nil || comprimiu || string(out) != string(raw) {
		t.Errorf("abaixo do gatilho = comprimiu %v err %v", comprimiu, err)
	}
}

func TestGrafoPipelineFailOpen(t *testing.T) {
	repo := repoComMemoria(t)
	p := NovoGrafoPipeline(repo, metering.PoliticaDeCompressao{GatilhoPercentual: 1, CaudaTurnos: 4, JanelaPorModelo: map[string]int{"gpt-4o": 10}}, nil, config.Reduce{})
	// JSON inválido -> original intacto, sem erro pelo Transform
	rk := []byte(`{quebrado`)
	out, err := p.Transform(context.Background(), rk)
	if err != nil || string(out) != string(rk) {
		t.Errorf("fail-open json = %s %v", out, err)
	}
	if _, _, err := p.Executar(rk); err == nil {
		t.Error("Executar json inválido deveria reportar erro (diagnóstico)")
	}
	// repo nil -> erro em Executar, fail-open em Transform
	pnil := GrafoPipeline{}
	out, err = pnil.Transform(context.Background(), rk)
	if err != nil || string(out) != string(rk) {
		t.Errorf("fail-open nil repo = %s %v", out, err)
	}
	// repo vazio (sem nós relevantes) -> não comprime, não injeta vazio
	pv := NovoGrafoPipeline(graph.NovoMemoriaRepo(), metering.PoliticaDeCompressao{GatilhoPercentual: 1, CaudaTurnos: 1, JanelaPorModelo: map[string]int{"gpt-4o": 10}}, nil, config.Reduce{})
	out2, comprimiu, _ := pv.Executar(corpoGrafo(300))
	if comprimiu {
		t.Errorf("sem memória não deveria comprimir: %s", out2)
	}
}

func TestPontoDeCorteNuncaSeparaTool(t *testing.T) {
	msgs := []any{
		map[string]any{"role": "system", "content": "s"},
		map[string]any{"role": "user", "content": "u1"},
		map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": "c1"}}},
		map[string]any{"role": "tool", "tool_call_id": "c1", "content": "r"},
		map[string]any{"role": "assistant", "content": "a2"},
		map[string]any{"role": "user", "content": "u2 recente"},
	}
	// cauda=1: só u2 preservada; corte deve ser antes de u1 (idx 1),
	// nunca entre assistant-tool_calls (2) e seu result (3).
	corte := PontoDeCorte(msgs, 1)
	if corte != 1 {
		t.Errorf("corte = %d (quer 1, antes do par tool)", corte)
	}
	// cauda cobrindo tudo -> 0
	if got := PontoDeCorte(msgs, 99); got != 0 {
		t.Errorf("cauda total = %d (quer 0)", got)
	}
	// cauda 0: corte no último user elegível sem separar o par
	if got := PontoDeCorte(msgs, 0); got < 0 || got > 5 {
		t.Errorf("cauda 0 = %d fora do intervalo", got)
	}
	// só system -> 0
	if got := PontoDeCorte([]any{map[string]any{"role": "system", "content": "s"}}, 1); got != 0 {
		t.Errorf("só system = %d", got)
	}
}

func TestMarcadorValidoECasos(t *testing.T) {
	if _, ok := MarcadorValido("sem marcador"); ok {
		t.Error("sem marcador aceito")
	}
	if _, ok := MarcadorValido(congelar("abc")); !ok {
		t.Error("congelado deveria validar")
	}
	a, b := congelar("mesmo"), congelar("mesmo")
	if a != b {
		t.Error("congelar não determinístico")
	}
	if _, ok := MarcadorValido("<<cg:sem-fim"); ok {
		t.Error("marcador sem >> aceito")
	}
}
