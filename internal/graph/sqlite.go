package graph

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteRepo persiste o grafo em SQLite via modernc (Go puro, sem CGO — RF-06).
type SQLiteRepo struct {
	db *sql.DB
}

// AbrirSQLite abre (ou cria) o banco em path, aplica o schema v1 e liga FK.
func AbrirSQLite(path string) (*SQLiteRepo, error) {
	if path == "" {
		return nil, fmt.Errorf("graph: caminho do SQLite obrigatório")
	}
	if dir := dirDe(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("graph: criar diretório %q: %w", dir, err)
		}
	}
	// _pragma=foreign_keys(1) garante FK mesmo com pool; busy_timeout evita
	// lock imediato entre sessões concorrentes do mesmo processo.
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("graph: abrir SQLite: %w", err)
	}
	// SQLite serializa escrita via arquivo; 1 conexão aberta evita "locked".
	db.SetMaxOpenConns(1)
	r := &SQLiteRepo{db: db}
	if err := r.migrar(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return r, nil
}

// Fechar encerra o banco.
func (r *SQLiteRepo) Fechar() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

func dirDe(path string) string {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return ""
	}
	if i == 0 {
		return "/"
	}
	return path[:i]
}

// migrar cria o schema v1 idempotente (3 tabelas + índices).
func (r *SQLiteRepo) migrar(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS sessoes (
			id TEXT PRIMARY KEY,
			nome TEXT NOT NULL DEFAULT '',
			criada_em TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS nos (
			id TEXT PRIMARY KEY,
			sessao_id TEXT NOT NULL REFERENCES sessoes(id),
			tipo TEXT NOT NULL,
			payload_json TEXT NOT NULL,
			lifecycle TEXT NOT NULL DEFAULT 'ACTIVE',
			criado_em TEXT NOT NULL,
			atualizado_em TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS arestas (
			id TEXT PRIMARY KEY,
			sessao_id TEXT NOT NULL,
			origem_id TEXT NOT NULL REFERENCES nos(id),
			destino_id TEXT NOT NULL REFERENCES nos(id),
			tipo TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_nos_sessao ON nos(sessao_id, lifecycle)`,
		`CREATE INDEX IF NOT EXISTS idx_arestas_sessao ON arestas(sessao_id)`,
	}
	for _, s := range stmts {
		if _, err := r.db.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("graph: migrar: %w", err)
		}
	}
	return nil
}

func (r *SQLiteRepo) garantirSessao(ctx context.Context, sessaoID string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO sessoes(id, nome, criada_em) VALUES (?, '', ?)`,
		sessaoID, time.Now().UTC())
	return err
}

// Carregar lê nós e arestas da sessão (sessão nova devolve grafo vazio).
func (r *SQLiteRepo) Carregar(sessaoID string) (*GrafoDeConhecimento, error) {
	if sessaoID == "" {
		return nil, fmt.Errorf("graph: sessao_id obrigatório")
	}
	ctx := context.Background()
	if err := r.garantirSessao(ctx, sessaoID); err != nil {
		return nil, err
	}
	g := &GrafoDeConhecimento{SessaoID: sessaoID}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, tipo, payload_json, lifecycle, criado_em, atualizado_em
		 FROM nos WHERE sessao_id = ? ORDER BY criado_em, id`, sessaoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n No
		var criado, atualizado string
		if err := rows.Scan(&n.ID, &n.Tipo, &n.Payload, &n.Lifecycle, &criado, &atualizado); err != nil {
			return nil, err
		}
		n.SessaoID = sessaoID
		n.CriadoEm, _ = time.Parse(time.RFC3339Nano, criado)
		n.AtualEm, _ = time.Parse(time.RFC3339Nano, atualizado)
		g.Nos = append(g.Nos, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows2, err := r.db.QueryContext(ctx,
		`SELECT id, origem_id, destino_id, tipo FROM arestas WHERE sessao_id = ? ORDER BY id`, sessaoID)
	if err != nil {
		return nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var a Aresta
		if err := rows2.Scan(&a.ID, &a.OrigemID, &a.DestinoID, &a.Tipo); err != nil {
			return nil, err
		}
		a.SessaoID = sessaoID
		g.Arestas = append(g.Arestas, a)
	}
	if err := rows2.Err(); err != nil {
		return nil, err
	}
	return g, nil
}

// Salvar persiste o grafo inteiro (upsert de nós e arestas).
func (r *SQLiteRepo) Salvar(g *GrafoDeConhecimento) error {
	if g == nil || g.SessaoID == "" {
		return fmt.Errorf("graph: sessao_id obrigatório")
	}
	for _, n := range g.Nos {
		if err := r.InserirNo(n); err != nil {
			return err
		}
	}
	for _, a := range g.Arestas {
		if err := r.InserirAresta(a); err != nil {
			return err
		}
	}
	return nil
}

// InserirNo grava um nó (upsert). Lifecycle omitido vira ACTIVE.
// Sem ID, nó idêntico (sessão, tipo, payload) já gravado é ignorado
// (idempotência do freeze, RF-05).
func (r *SQLiteRepo) InserirNo(no No) error {
	if err := ValidarNo(no); err != nil {
		return err
	}
	ctx := context.Background()
	if err := r.garantirSessao(ctx, no.SessaoID); err != nil {
		return err
	}
	if no.ID == "" {
		var existe int
		if err := r.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM nos WHERE sessao_id = ? AND tipo = ? AND payload_json = ?`,
			no.SessaoID, string(no.Tipo), no.Payload).Scan(&existe); err == nil && existe > 0 {
			return nil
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
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO nos(id, sessao_id, tipo, payload_json, lifecycle, criado_em, atualizado_em)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET tipo=excluded.tipo, payload_json=excluded.payload_json,
		   lifecycle=excluded.lifecycle, atualizado_em=excluded.atualizado_em`,
		no.ID, no.SessaoID, string(no.Tipo), no.Payload, string(no.Lifecycle),
		no.CriadoEm.Format(time.RFC3339Nano), no.AtualEm.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("graph: inserir nó: %w", err)
	}
	return nil
}

// InserirAresta valida tipos/FK/ciclo e, em supersede, aposenta o destino.
func (r *SQLiteRepo) InserirAresta(a Aresta) error {
	if a.SessaoID == "" {
		return fmt.Errorf("graph: sessao_id obrigatório")
	}
	if !a.Tipo.Valido() {
		return fmt.Errorf("graph: tipo de aresta inválido %q", a.Tipo)
	}
	ctx := context.Background()
	if err := r.garantirSessao(ctx, a.SessaoID); err != nil {
		return err
	}
	// FK lógica: ambos os nós precisam existir na mesma sessão (EC-01).
	for _, par := range []struct{ id, rotulo string }{{a.OrigemID, "origem"}, {a.DestinoID, "destino"}} {
		var sessao string
		err := r.db.QueryRowContext(ctx, `SELECT sessao_id FROM nos WHERE id = ?`, par.id).Scan(&sessao)
		if err == sql.ErrNoRows {
			return fmt.Errorf("graph: nó %s %q inexistente (EC-01)", par.rotulo, par.id)
		}
		if err != nil {
			return err
		}
		if sessao != a.SessaoID {
			return fmt.Errorf("graph: aresta entre sessões distintas")
		}
	}
	if a.Tipo == Supersede {
		// Ciclo EC-03: destino já alcança origem via cadeia supersede?
		if r.alcancaSupersede(ctx, a.DestinoID, a.OrigemID, a.SessaoID) {
			return fmt.Errorf("graph: ciclo de supersede %s->%s (EC-03)", a.OrigemID, a.DestinoID)
		}
	}
	if a.ID == "" {
		a.ID = NovoID()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO arestas(id, sessao_id, origem_id, destino_id, tipo) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET origem_id=excluded.origem_id,
		   destino_id=excluded.destino_id, tipo=excluded.tipo`,
		a.ID, a.SessaoID, a.OrigemID, a.DestinoID, string(a.Tipo))
	if err != nil {
		return fmt.Errorf("graph: inserir aresta: %w", err)
	}
	if a.Tipo == Supersede {
		if _, err := r.db.ExecContext(ctx,
			`UPDATE nos SET lifecycle = ?, atualizado_em = ? WHERE id = ?`,
			string(Superseded), time.Now().UTC().Format(time.RFC3339Nano), a.DestinoID); err != nil {
			return fmt.Errorf("graph: aposentar superseded: %w", err)
		}
	}
	return nil
}

// alcancaSupersede segue a cadeia supersede a partir de `de` procurando `para`.
func (r *SQLiteRepo) alcancaSupersede(ctx context.Context, de, para, sessaoID string) bool {
	visitados := map[string]bool{}
	atual := de
	for {
		if atual == para {
			return true
		}
		if visitados[atual] {
			return false
		}
		visitados[atual] = true
		var proximo string
		err := r.db.QueryRowContext(ctx,
			`SELECT destino_id FROM arestas WHERE sessao_id = ? AND tipo = ? AND origem_id = ? LIMIT 1`,
			sessaoID, string(Supersede), atual).Scan(&proximo)
		if err != nil || proximo == "" {
			return false
		}
		atual = proximo
	}
}

// Transitar muda o lifecycle de um nó (RF-04).
func (r *SQLiteRepo) Transitar(noID string, novo Lifecycle) error {
	if !novo.Valido() {
		return fmt.Errorf("graph: lifecycle inválido %q", novo)
	}
	ctx := context.Background()
	res, err := r.db.ExecContext(ctx,
		`UPDATE nos SET lifecycle = ?, atualizado_em = ? WHERE id = ?`,
		string(novo), time.Now().UTC().Format(time.RFC3339Nano), noID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("graph: nó %q inexistente", noID)
	}
	return nil
}

// Projetar devolve a projeção textual dos ACTIVE relevantes (RF-05).
func (r *SQLiteRepo) Projetar(topico, sessaoID string) (string, error) {
	g, err := r.Carregar(sessaoID)
	if err != nil {
		return "", err
	}
	return ProjetarNos(g.Nos, topico), nil
}

var _ RepositorioDeGrafo = (*SQLiteRepo)(nil)
