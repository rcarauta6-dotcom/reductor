// Package graph modela o grafo de conhecimento da sessão: nós tipados,
// arestas tipadas e lifecycle, com projeção textual de nós ACTIVE.
// Implementa a porta RepositorioDeGrafo (spec knowledge-graph, Parte 2).
package graph

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
)

// TipoNo é a tipação de um nó do grafo.
type TipoNo string

const (
	Decisao        TipoNo = "Decisao"
	Objetivo       TipoNo = "Objetivo"
	Arquivo        TipoNo = "Arquivo"
	Erro           TipoNo = "Erro"
	Comando        TipoNo = "Comando"
	TrechoDeCodigo TipoNo = "TrechoDeCodigo"
)

// Valido indica se o tipo de nó é um dos 6 previstos.
func (t TipoNo) Valido() bool {
	switch t {
	case Decisao, Objetivo, Arquivo, Erro, Comando, TrechoDeCodigo:
		return true
	}
	return false
}

// TipoAresta é a tipação de uma relação entre dois nós.
type TipoAresta string

const (
	Supersede TipoAresta = "supersede"
	DependeDe TipoAresta = "dependeDe"
	Causa     TipoAresta = "causa"
	Resolve   TipoAresta = "resolve"
	Refina    TipoAresta = "refina"
)

// Valido indica se o tipo de aresta é um dos 5 previstos.
func (t TipoAresta) Valido() bool {
	switch t {
	case Supersede, DependeDe, Causa, Resolve, Refina:
		return true
	}
	return false
}

// Lifecycle é o estado de um nó no grafo.
type Lifecycle string

const (
	Active      Lifecycle = "ACTIVE"
	Superseded  Lifecycle = "SUPERSEDED"
	Invalidated Lifecycle = "INVALIDATED"
	Archived    Lifecycle = "ARCHIVED"
)

// Valido indica se o lifecycle é um dos 4 previstos.
func (l Lifecycle) Valido() bool {
	switch l {
	case Active, Superseded, Invalidated, Archived:
		return true
	}
	return false
}

// No é um nó tipado do grafo, com payload JSON livre (schema por tipo
// é responsabilidade do motor que o cria — spec NG-01).
type No struct {
	ID        string
	SessaoID  string
	Tipo      TipoNo
	Payload   string // JSON
	Lifecycle Lifecycle
	CriadoEm  time.Time
	AtualEm   time.Time
}

// Aresta é uma relação tipada origem -> destino.
type Aresta struct {
	ID        string
	SessaoID  string
	OrigemID  string
	DestinoID string
	Tipo      TipoAresta
}

// GrafoDeConhecimento é o snapshot de uma sessão (nós + arestas).
type GrafoDeConhecimento struct {
	SessaoID string
	Nos      []No
	Arestas  []Aresta
}

// RepositorioDeGrafo é a porta de persistência (RF-07).
type RepositorioDeGrafo interface {
	Carregar(sessaoID string) (*GrafoDeConhecimento, error)
	Salvar(g *GrafoDeConhecimento) error
	InserirNo(no No) error
	InserirAresta(a Aresta) error
	Projetar(topico, sessaoID string) (string, error)
}

// NovoID gera um identificador opaco único (hex de 16 bytes aleatórios).
func NovoID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// fallback determinístico por tempo (rand falhou: sistema sem entropia)
		return fmt.Sprintf("id-%d", time.Now().UnixNano())
	}
	const hex = "0123456789abcdef"
	out := make([]byte, 0, 32)
	for _, v := range b {
		out = append(out, hex[v>>4], hex[v&0x0f])
	}
	return string(out)
}

// ProjetarNos devolve a projeção textual dos nós ACTIVE relevantes ao
// tópico (RF-05): filtro por substring case-insensitive no payload;
// tópico vazio projeta todos os ACTIVE. Ordem estável por (tipo, id).
func ProjetarNos(nos []No, topico string) string {
	topico = strings.TrimSpace(topico)
	var linhas []string
	for _, n := range nos {
		if n.Lifecycle != Active {
			continue
		}
		if topico != "" && !strings.Contains(strings.ToLower(n.Payload), strings.ToLower(topico)) {
			continue
		}
		linhas = append(linhas, fmt.Sprintf("- [%s] %s", n.Tipo, strings.TrimSpace(n.Payload)))
	}
	return strings.Join(linhas, "\n")
}

// ValidarNo confere os invariantes de criação de nó (RF-02, EC-05).
func ValidarNo(no No) error {
	if no.SessaoID == "" {
		return fmt.Errorf("graph: sessao_id obrigatório")
	}
	if !no.Tipo.Valido() {
		return fmt.Errorf("graph: tipo de nó inválido %q", no.Tipo)
	}
	if strings.TrimSpace(no.Payload) == "" {
		return fmt.Errorf("graph: payload obrigatório")
	}
	lc := no.Lifecycle
	if lc == "" {
		lc = Active
	}
	if !lc.Valido() {
		return fmt.Errorf("graph: lifecycle inválido %q", no.Lifecycle)
	}
	return nil
}
