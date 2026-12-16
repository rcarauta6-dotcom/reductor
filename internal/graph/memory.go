package graph

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// MemoriaRepo é a implementação em memória do RepositorioDeGrafo.
// Útil para testes e para operar sem arquivo SQLite (fail-open do pipeline).
type MemoriaRepo struct {
	mu       sync.Mutex
	sessoes  map[string]struct{}
	nos      map[string]No // id -> nó
	arestas  map[string]Aresta
	ordemNos []string
	ordemAr  []string
}

// NovoMemoriaRepo cria um repositório vazio em memória.
func NovoMemoriaRepo() *MemoriaRepo {
	return &MemoriaRepo{
		sessoes: map[string]struct{}{},
		nos:     map[string]No{},
		arestas: map[string]Aresta{},
	}
}

func (r *MemoriaRepo) garantirSessao(sessaoID string) {
	if sessaoID == "" {
		return
	}
	r.sessoes[sessaoID] = struct{}{}
}

// Carregar devolve o grafo da sessão; sessão desconhecida devolve grafo
// vazio (EC-02: cria sessão sob demanda, sem erro).
func (r *MemoriaRepo) Carregar(sessaoID string) (*GrafoDeConhecimento, error) {
	if sessaoID == "" {
		return nil, fmt.Errorf("graph: sessao_id obrigatório")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.garantirSessao(sessaoID)
	g := &GrafoDeConhecimento{SessaoID: sessaoID}
	for _, id := range r.ordemNos {
		n := r.nos[id]
		if n.SessaoID == sessaoID {
			g.Nos = append(g.Nos, n)
		}
	}
	for _, id := range r.ordemAr {
		a := r.arestas[id]
		if a.SessaoID == sessaoID {
			g.Arestas = append(g.Arestas, a)
		}
	}
	return g, nil
}

// Salvar persiste o grafo inteiro da sessão (upsert por id).
func (r *MemoriaRepo) Salvar(g *GrafoDeConhecimento) error {
	if g == nil || g.SessaoID == "" {
		return fmt.Errorf("graph: sessao_id obrigatório")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.garantirSessao(g.SessaoID)
	for _, n := range g.Nos {
		if err := r.inserirNoLocked(n); err != nil {
			return err
		}
	}
	for _, a := range g.Arestas {
		if err := r.inserirArestaLocked(a); err != nil {
			return err
		}
	}
	return nil
}

// InserirNo insere um nó com lifecycle inicial ACTIVE quando omitido.
func (r *MemoriaRepo) InserirNo(no No) error {
	if err := ValidarNo(no); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inserirNoLocked(no)
}

func (r *MemoriaRepo) inserirNoLocked(no No) error {
	if err := ValidarNo(no); err != nil {
		return err
	}
	// Idempotência: mesmo (sessão, tipo, payload) já presente -> nada a fazer
	// (o freeze do pipeline reextrai a cada disparo; duplicar quebraria RF-05).
	if no.ID == "" {
		for _, id := range r.ordemNos {
			ex := r.nos[id]
			if ex.SessaoID == no.SessaoID && ex.Tipo == no.Tipo && ex.Payload == no.Payload {
				return nil
			}
		}
	}
	now := time.Now().UTC()
	if no.ID == "" {
		no.ID = NovoID()
	}
	if no.Lifecycle == "" {
		no.Lifecycle = Active
	}
	if no.CriadoEm.IsZero() {
		no.CriadoEm = now
	}
	if no.AtualEm.IsZero() {
		no.AtualEm = now
	}
	if _, existe := r.nos[no.ID]; !existe {
		r.ordemNos = append(r.ordemNos, no.ID)
	}
	r.nos[no.ID] = no
	r.garantirSessao(no.SessaoID)
	return nil
}

// InserirAresta valida FK (origem/destino existem, EC-01) e ciclo de
// supersede (EC-03) antes de persistir.
func (r *MemoriaRepo) InserirAresta(a Aresta) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inserirArestaLocked(a)
}

func (r *MemoriaRepo) inserirArestaLocked(a Aresta) error {
	if a.SessaoID == "" {
		return fmt.Errorf("graph: sessao_id obrigatório")
	}
	if !a.Tipo.Valido() {
		return fmt.Errorf("graph: tipo de aresta inválido %q", a.Tipo)
	}
	orig, okO := r.nos[a.OrigemID]
	dest, okD := r.nos[a.DestinoID]
	if !okO {
		return fmt.Errorf("graph: nó origem %q inexistente (EC-01)", a.OrigemID)
	}
	if !okD {
		return fmt.Errorf("graph: nó destino %q inexistente (EC-01)", a.DestinoID)
	}
	if orig.SessaoID != a.SessaoID || dest.SessaoID != a.SessaoID {
		return fmt.Errorf("graph: aresta entre sessões distintas")
	}
	if a.Tipo == Supersede && r.criaCicloSupersedeLocked(a) {
		return fmt.Errorf("graph: ciclo de supersede %s->%s (EC-03)", a.OrigemID, a.DestinoID)
	}
	if a.ID == "" {
		a.ID = NovoID()
	}
	if _, existe := r.arestas[a.ID]; !existe {
		r.ordemAr = append(r.ordemAr, a.ID)
	}
	r.arestas[a.ID] = a
	r.garantirSessao(a.SessaoID)

	// Fluxo alternativo A: supersede aposenta o nó anterior.
	if a.Tipo == Supersede {
		r.transitarLocked(a.DestinoID, Superseded)
	}
	return nil
}

// criaCicloSupersedeLocked verifica se origem já alcança destino via
// cadeia de supersede existente (A->B->A rejeitado, EC-03).
func (r *MemoriaRepo) criaCicloSupersedeLocked(nova Aresta) bool {
	visitados := map[string]bool{}
	// segue arestas supersede a partir do destino; se chegar à origem, ciclo.
	atual := nova.DestinoID
	for {
		if atual == nova.OrigemID {
			return true
		}
		if visitados[atual] {
			return false
		}
		visitados[atual] = true
		proximo := ""
		for _, id := range r.ordemAr {
			ar := r.arestas[id]
			if ar.Tipo == Supersede && ar.OrigemID == atual {
				proximo = ar.DestinoID
				break
			}
		}
		if proximo == "" {
			return false
		}
		atual = proximo
	}
}

// Transitar muda o lifecycle de um nó gravando timestamp (RF-04).
func (r *MemoriaRepo) Transitar(noID string, novo Lifecycle) error {
	if !novo.Valido() {
		return fmt.Errorf("graph: lifecycle inválido %q", novo)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.nos[noID]; !ok {
		return fmt.Errorf("graph: nó %q inexistente", noID)
	}
	r.transitarLocked(noID, novo)
	return nil
}

func (r *MemoriaRepo) transitarLocked(noID string, novo Lifecycle) {
	n := r.nos[noID]
	n.Lifecycle = novo
	n.AtualEm = time.Now().UTC()
	r.nos[noID] = n
}

// Projetar devolve a projeção textual dos ACTIVE relevantes (RF-05).
func (r *MemoriaRepo) Projetar(topico, sessaoID string) (string, error) {
	g, err := r.Carregar(sessaoID)
	if err != nil {
		return "", err
	}
	return ProjetarNos(g.Nos, topico), nil
}

var _ RepositorioDeGrafo = (*MemoriaRepo)(nil)

// --- utilidades de leitura para testes/diagnóstico ---

// NoPorID devolve o nó pelo id (ok=false se ausente).
func (r *MemoriaRepo) NoPorID(id string) (No, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.nos[id]
	return n, ok
}

// Texto projetado sem espaços extras (helper p/ projeção estável).
func textoProjetado(nos []No, topico string) string {
	return strings.TrimSpace(ProjetarNos(nos, topico))
}
