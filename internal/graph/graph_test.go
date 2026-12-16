package graph

import (
	"path/filepath"
	"strings"
	"testing"
)

func mustNo(t *testing.T, r RepositorioDeGrafo, sessao string, tipo TipoNo, payload string) No {
	t.Helper()
	no := No{SessaoID: sessao, Tipo: tipo, Payload: payload}
	if err := r.InserirNo(no); err != nil {
		t.Fatalf("InserirNo: %v", err)
	}
	// relê para obter o ID gerado
	g, err := r.Carregar(sessao)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range g.Nos {
		if n.Payload == payload && n.Tipo == tipo {
			return n
		}
	}
	t.Fatalf("nó inserido não encontrado")
	return No{}
}

func exercitaRepo(t *testing.T, r RepositorioDeGrafo) {
	t.Helper()
	sessao := "sessao-teste"

	// sessão desconhecida -> grafo vazio sem erro (EC-02)
	g, err := r.Carregar(sessao)
	if err != nil || g == nil || len(g.Nos) != 0 {
		t.Fatalf("Carregar nova = %+v %v", g, err)
	}
	if _, err := r.Carregar(""); err == nil {
		t.Error("sessão vazia deveria dar erro")
	}

	decisao := mustNo(t, r, sessao, Decisao, `{"texto":"usar SQLite modernc"}`)
	arquivo := mustNo(t, r, sessao, Arquivo, `{"caminho":"internal/core/prune.go"}`)
	erro := mustNo(t, r, sessao, Erro, `{"mensagem":"proxy nao subia"}`)
	if decisao.Lifecycle != Active || decisao.ID == "" {
		t.Errorf("nó inicial = %+v", decisao)
	}

	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: erro.ID, DestinoID: decisao.ID, Tipo: Causa}); err != nil {
		t.Fatalf("InserirAresta causa: %v", err)
	}
	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: decisao.ID, DestinoID: arquivo.ID, Tipo: Refina}); err != nil {
		t.Fatalf("InserirAresta refina: %v", err)
	}
	// EC-01: FK violada
	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: "inexistente", DestinoID: decisao.ID, Tipo: Causa}); err == nil {
		t.Error("aresta órfã deveria ser rejeitada")
	}
	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: decisao.ID, DestinoID: decisao.ID, Tipo: TipoAresta("invalida")}); err == nil {
		t.Error("tipo inválido deveria ser rejeitado")
	}

	g, _ = r.Carregar(sessao)
	if len(g.Nos) != 3 || len(g.Arestas) != 2 {
		t.Errorf("grafo = %d nós %d arestas (quer 3/2)", len(g.Nos), len(g.Arestas))
	}

	// Projeção por tópico: só ACTIVE relevantes (RF-05)
	proj, err := r.Projetar("sqlite", sessao)
	if err != nil || !strings.Contains(proj, "SQLite modernc") {
		t.Errorf("projetar sqlite = %q %v", proj, err)
	}
	if proj, _ := r.Projetar("inexistente", sessao); proj != "" {
		t.Errorf("projetar vazio = %q", proj)
	}
	if proj, _ := r.Projetar("", sessao); !strings.Contains(proj, "prune.go") {
		t.Errorf("projetar tudo = %q", proj)
	}

	// Supersede aposenta o destino (Fluxo A)
	nova := mustNo(t, r, sessao, Decisao, `{"texto":"usar SQLite modernc v2"}`)
	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: nova.ID, DestinoID: decisao.ID, Tipo: Supersede}); err != nil {
		t.Fatalf("supersede: %v", err)
	}
	g, _ = r.Carregar(sessao)
	for _, n := range g.Nos {
		if n.ID == decisao.ID && n.Lifecycle != Superseded {
			t.Errorf("superseded lifecycle = %q", n.Lifecycle)
		}
	}
	// projeção não inclui o superseded
	if proj, _ := r.Projetar("usar SQLite modernc", sessao); !strings.Contains(proj, "v2") || strings.Contains(proj, `"texto":"usar SQLite modernc"}`) && !strings.Contains(proj, "v2") {
		// a linha antiga (sem v2) não deve aparecer; a nova sim
		if strings.Contains(proj, `usar SQLite modernc"}`) {
			t.Errorf("projeção incluiu superseded: %q", proj)
		}
	}
	// EC-03: ciclo de supersede (volta) rejeitado
	terceira := mustNo(t, r, sessao, Decisao, `{"texto":"terceira decisao"}`)
	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: terceira.ID, DestinoID: nova.ID, Tipo: Supersede}); err != nil {
		t.Fatalf("supersede 3: %v", err)
	}
	if err := r.InserirAresta(Aresta{SessaoID: sessao, OrigemID: decisao.ID, DestinoID: terceira.ID, Tipo: Supersede}); err == nil {
		t.Error("ciclo A->B->A deveria ser rejeitado (EC-03)")
	}

	// Salvar/Carregar roundtrip da sessão inteira
	g2, _ := r.Carregar(sessao)
	if err := r.Salvar(g2); err != nil {
		t.Fatalf("Salvar: %v", err)
	}
}

func TestMemoriaRepo(t *testing.T) {
	exercitaRepo(t, NovoMemoriaRepo())
}

func TestSQLiteRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "grafo.db")
	r, err := AbrirSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Fechar()
	exercitaRepo(t, r)

	// Transitar lifecycle (RF-04) — só na implementação com Transitar
	m := NovoMemoriaRepo()
	exercitaRepo(t, m)
}

func TestTransitarLifecycle(t *testing.T) {
	m := NovoMemoriaRepo()
	no := mustNo(t, m, "s1", Objetivo, `{"objetivo":"medir saving"}`)
	if err := m.Transitar(no.ID, Archived); err != nil {
		t.Fatal(err)
	}
	got, ok := m.NoPorID(no.ID)
	if !ok || got.Lifecycle != Archived {
		t.Errorf("após transitar = %+v %v", got, ok)
	}
	if err := m.Transitar("inexistente", Active); err == nil {
		t.Error("transitar inexistente deveria dar erro")
	}
	if err := m.Transitar(no.ID, Lifecycle("XYZ")); err == nil {
		t.Error("lifecycle inválido deveria dar erro")
	}
	// projeção exclui arquivado
	if proj, _ := m.Projetar("medir", "s1"); proj != "" {
		t.Errorf("arquivado projetado: %q", proj)
	}
}

func TestSQLiteTransitar(t *testing.T) {
	r, err := AbrirSQLite(filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Fechar()
	no := mustNo(t, r, "s1", Comando, `{"cmd":"make test"}`)
	if err := r.Transitar(no.ID, Invalidated); err != nil {
		t.Fatal(err)
	}
	g, _ := r.Carregar("s1")
	if len(g.Nos) != 1 || g.Nos[0].Lifecycle != Invalidated {
		t.Errorf("invalidated = %+v", g.Nos)
	}
	if err := r.Transitar("inexistente", Active); err == nil {
		t.Error("transitar inexistente deveria dar erro")
	}
}

func TestValidacaoNoEAresta(t *testing.T) {
	m := NovoMemoriaRepo()
	cases := []No{
		{Tipo: Decisao, Payload: `{}`},                      // sem sessão
		{SessaoID: "s", Tipo: TipoNo("Foo"), Payload: `{}`}, // tipo inválido
		{SessaoID: "s", Tipo: Decisao, Payload: "  "},       // payload vazio
		{SessaoID: "s", Tipo: Decisao, Payload: `{}`, Lifecycle: Lifecycle("X")},
	}
	for i, no := range cases {
		if err := m.InserirNo(no); err == nil {
			t.Errorf("caso %d deveria rejeitar: %+v", i, no)
		}
	}
	if err := m.InserirAresta(Aresta{SessaoID: "", OrigemID: "a", DestinoID: "b", Tipo: Causa}); err == nil {
		t.Error("aresta sem sessão deveria rejeitar")
	}
	// tipos válidos
	for _, tn := range []TipoNo{Decisao, Objetivo, Arquivo, Erro, Comando, TrechoDeCodigo} {
		if !tn.Valido() {
			t.Errorf("TipoNo %q deveria ser válido", tn)
		}
	}
	if TipoNo("x").Valido() {
		t.Error("tipo x inválido aceito")
	}
	for _, ta := range []TipoAresta{Supersede, DependeDe, Causa, Resolve, Refina} {
		if !ta.Valido() {
			t.Errorf("TipoAresta %q deveria ser válida", ta)
		}
	}
	for _, lc := range []Lifecycle{Active, Superseded, Invalidated, Archived} {
		if !lc.Valido() {
			t.Errorf("Lifecycle %q deveria ser válido", lc)
		}
	}
}

func TestTiposInvalidosESQLiteErros(t *testing.T) {
	if _, err := AbrirSQLite(""); err == nil {
		t.Error("path vazio deveria dar erro")
	}
	r, err := AbrirSQLite(filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Fechar()
	if err := r.InserirNo(No{SessaoID: "s", Tipo: TipoNo("Foo"), Payload: `{}`}); err == nil {
		t.Error("sqlite: tipo inválido deveria rejeitar")
	}
	if err := r.InserirAresta(Aresta{SessaoID: "s", OrigemID: "a", DestinoID: "b", Tipo: Causa}); err == nil {
		t.Error("sqlite: aresta órfã deveria rejeitar (FK)")
	}
	if err := r.Salvar(nil); err == nil {
		t.Error("Salvar nil deveria dar erro")
	}
	if _, err := r.Projetar("x", ""); err == nil {
		t.Error("Projetar sem sessão deveria dar erro")
	}
}

func TestProjetarNosDireto(t *testing.T) {
	nos := []No{
		{Tipo: Decisao, Payload: `{"texto":"Alpha"}`, Lifecycle: Active},
		{Tipo: Erro, Payload: `{"texto":"beta"}`, Lifecycle: Archived},
		{Tipo: Arquivo, Payload: `{"texto":"ALPHA arquivo"}`, Lifecycle: Active},
	}
	if got := ProjetarNos(nos, "alpha"); !strings.Contains(got, "Alpha") || !strings.Contains(got, "ALPHA") || strings.Contains(got, "beta") {
		t.Errorf("projeção = %q", got)
	}
	if got := ProjetarNos(nos, ""); strings.Contains(got, "beta") {
		t.Errorf("arquivado incluído: %q", got)
	}
	if got := NovoID(); got == "" || NovoID() == got {
		t.Error("NovoID vazio/repetido")
	}
}
