package core

import (
	"encoding/json"
	"strings"
	"testing"

	"contextgraph/internal/config"
	"contextgraph/internal/graph"
	"contextgraph/internal/metering"
)

func msgsHist(tokensRepetidos int) []any {
	return []any{
		map[string]any{"role": "system", "content": "sys"},
		map[string]any{"role": "user", "content": "preciso decidir sobre sqlite, arquivo internal/core/prune.go"},
		map[string]any{"role": "assistant", "content": "decidi usar sqlite modernc sem cgo. Rodei: go test ./... e deu error de porta ocupada no arquivo cmd/contextgraph/serve.go. Comando: make test"},
		map[string]any{"role": "tool", "tool_call_id": "c1", "content": "panic: falha ao subir, traceback aqui"},
		map[string]any{"role": "user", "content": strings.Repeat("contexto generico irrelevante ", tokensRepetidos)},
	}
}

func TestExtrairTiposEDedup(t *testing.T) {
	e := ExtratorPadrao()
	msgs := msgsHist(3)
	nos := e.Extrair(msgs, 4, "proxy-local") // corte=4: só o histórico (sem o último user)
	porTipo := map[graph.TipoNo]int{}
	for _, n := range nos {
		porTipo[n.Tipo]++
		if n.Lifecycle != graph.Active || n.SessaoID != "proxy-local" {
			t.Errorf("nó = %+v", n)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(n.Payload), &m); err != nil {
			t.Errorf("payload inválido %q: %v", n.Payload, err)
		}
	}
	for _, tipo := range []graph.TipoNo{graph.Decisao, graph.Erro, graph.Arquivo, graph.Comando} {
		if porTipo[tipo] == 0 {
			t.Errorf("esperava nós de %s, got %v", tipo, porTipo)
		}
	}
	// determinismo: mesma entrada -> mesmos payloads na mesma ordem
	nos2 := e.Extrair(msgs, 4, "proxy-local")
	if len(nos) != len(nos2) {
		t.Fatalf("não determinístico: %d vs %d", len(nos), len(nos2))
	}
	for i := range nos {
		if nos[i].Tipo != nos2[i].Tipo || nos[i].Payload != nos2[i].Payload {
			t.Errorf("ordem/payload divergiu no índice %d", i)
		}
	}
	// corte 0 / sessão vazia -> nada
	if got := e.Extrair(msgs, 0, "s"); len(got) != 0 {
		t.Errorf("corte 0 = %d nós", len(got))
	}
	if got := e.Extrair(msgs, 4, ""); len(got) != 0 {
		t.Errorf("sessão vazia = %d nós", len(got))
	}
}

func TestExtrairLimites(t *testing.T) {
	e := ExtratorDeNos{MaxPorTipo: 1, MaxTextoRunas: 10}
	msgs := []any{
		map[string]any{"role": "user", "content": "decidi A em a.go, decidi B em b.go, decidi C em c.go"},
	}
	nos := e.Extrair(msgs, 1, "s")
	// no máximo 1 por tipo; payloads truncados a ~10 runas (+…)
	for _, n := range nos {
		if len([]rune(n.Payload)) > 30 {
			t.Errorf("payload não truncado: %q", n.Payload)
		}
	}
	decisoes := 0
	for _, n := range nos {
		if n.Tipo == graph.Decisao {
			decisoes++
		}
	}
	if decisoes > 1 {
		t.Errorf("cap por tipo violado: %d decisões", decisoes)
	}
}

func TestExtrairEInserir(t *testing.T) {
	e := ExtratorPadrao()
	repo := graph.NovoMemoriaRepo()
	n, err := e.ExtrairEInserir(msgsHist(2), 4, "s1", repo)
	if err != nil || n == 0 {
		t.Fatalf("inseridos = %d err %v", n, err)
	}
	g, _ := repo.Carregar("s1")
	if len(g.Nos) != n {
		t.Errorf("grafo = %d nós, inseridos %d", len(g.Nos), n)
	}
	if _, err := e.ExtrairEInserir(msgsHist(2), 4, "s1", nil); err == nil {
		t.Error("repo nil deveria dar erro")
	}
}

func TestGrafoPipelineExtraiAutomaticamente(t *testing.T) {
	// repo VAZIO: sem seed manual, a extração do histórico alimenta a projeção.
	repo := graph.NovoMemoriaRepo()
	pol := metering.PoliticaDeCompressao{
		GatilhoPercentual: 1,
		CaudaTurnos:       1,
		JanelaPorModelo:   map[string]int{"gpt-4o": 1000},
	}
	p := NovoGrafoPipeline(repo, pol, nil, config.Reduce{Enabled: true, KeepSystem: true})
	longo := strings.Repeat("texto antigo generico ", 300)
	raw := `{"model":"gpt-4o","messages":[` +
		`{"role":"system","content":"sys sagrado"},` +
		`{"role":"user","content":"decidi usar sqlite, veja internal/core/prune.go"},` +
		`{"role":"assistant","content":"error: porta ocupada em cmd/contextgraph/serve.go"},` +
		`{"role":"user","content":"` + longo + `"},` +
		`{"role":"user","content":"e a decisao sobre sqlite?"}` +
		`]}`
	out, comprimiu, err := p.Executar([]byte(raw))
	if err != nil || !comprimiu {
		t.Fatalf("comprimiu=%v err=%v (extração automática falhou)", comprimiu, err)
	}
	texto := string(out)
	for _, want := range []string{"sqlite", "prune.go", "sys sagrado", "e a decisao sobre sqlite?"} {
		if !strings.Contains(texto, want) {
			t.Errorf("saída sem %q:\n%s", want, texto)
		}
	}
	// grafo foi populado pela extração
	g, _ := repo.Carregar("proxy-local")
	if len(g.Nos) == 0 {
		t.Error("extração não populou o grafo")
	}
	// idempotência prática: segunda execução comprime igual (freeze)
	out2, _, _ := p.Executar([]byte(raw))
	if string(out2) != string(out) {
		t.Error("segunda execução divergiu (congelamento)")
	}
}
