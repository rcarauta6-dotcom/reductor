// Package config concentra o estado da Parte 1 do ContextGraph:
// YAML de usuário com override por variáveis de ambiente. Sem persistência.
package config

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Reduce configura a redução determinística de contexto (Parte 3).
// O proxy reduz o payload de `messages` protegendo system e os últimos
// `KeepRecent` turnos; o resto (contexto antigo) é abatido em `Percent%`
// apenas quando o prompt estimado (chars/4) passa de `ThresholdTokens`.
//
// `Mode` escolhe o algoritmo do abatimento:
//   - "trunc": poda cega por posição (liga o mais recente ao mais antigo,
//     trunca/descarta até caber no orçamento). Determinístico.
//   - "smart" (padrão): 2 estágios determinísticos — M1 dedup lossless de
//     unidades repetidas + M2 seleção por saliência (IDF + recência) para
//     preencher o orçamento mantendo o mais informativo.
//
// `Recency` (só em modo smart, fração 0..0.95): reserva desse fração do
// orçamento para o conteúdo mais recente (por posição), garantindo que a
// instrução atual sobreviva mesmo com keep_recent=0; o resto é preenchido
// por saliência.
type Reduce struct {
	Enabled         bool    `yaml:"enabled"`
	Mode            string  `yaml:"mode"` // "trunc" | "smart"
	Percent         int     `yaml:"percent"`
	ThresholdTokens int     `yaml:"threshold_tokens"`
	KeepSystem      bool    `yaml:"keep_system"`
	KeepRecent      int     `yaml:"keep_recent"`
	Recency         float64 `yaml:"recency"`
	// Metering liga a medição real de tokens (tiktoken) no lugar da
	// estimativa chars/4 para o gatilho de ThresholdTokens.
	Metering bool `yaml:"metering"`
	// GraphPath é o arquivo SQLite do grafo de conhecimento (Parte 2);
	// vazio = grafo só em memória (sem persistência).
	GraphPath string `yaml:"graph_path"`
}

// Config é o estado único da Parte 1 (stateless, sem banco).
type Config struct {
	Provider         string              `yaml:"provider"`
	BaseURL          string              `yaml:"base_url"`
	Listen           string              `yaml:"listen"`
	Keys             map[string][]string `yaml:"keys"`
	TimeoutNonStream string              `yaml:"timeout_non_stream"`
	TimeoutStream    string              `yaml:"timeout_stream"`
	LogLevel         string              `yaml:"log_level"`
	Reduce           Reduce              `yaml:"reduce"`
}

const (
	// DefaultListen é o endpoint local padrão do proxy.
	DefaultListen = "127.0.0.1:8080"
	// DefaultTimeoutNonStream / DefaultTimeoutStream cobrem RNF de timeout.
	DefaultTimeoutNonStream = "30s"
	DefaultTimeoutStream    = "10m"
)

// Default devolve uma config com os padrões da Parte 1.
func Default() *Config {
	return &Config{
		Provider:         "openai",
		BaseURL:          "https://api.openai.com/v1",
		Listen:           DefaultListen,
		Keys:             map[string][]string{},
		TimeoutNonStream: DefaultTimeoutNonStream,
		TimeoutStream:    DefaultTimeoutStream,
		LogLevel:         "info",
		Reduce: Reduce{
			Enabled:         false,
			Mode:            "smart",
			Percent:         20,
			ThresholdTokens: 300,
			KeepSystem:      true,
			KeepRecent:      2,
			Recency:         0.4,
		},
	}
}

// Load lê o YAML em path (quando existir) e aplica overrides de ambiente.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("config: arquivo %q não encontrado (rode 'contextgraph init' primeiro)", path)
			}
			return nil, fmt.Errorf("config: leitura de %q: %w", path, err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("config: YAML inválido em %q: %w", path, err)
		}
	}
	cfg.applyEnv()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// applyEnv aplica variáveis com prefixo CG_ sobre o YAML.
func (c *Config) applyEnv() {
	if v := os.Getenv("CG_PROVIDER"); v != "" {
		c.Provider = v
	}
	if v := os.Getenv("CG_BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("CG_LISTEN"); v != "" {
		c.Listen = v
	}
	if v := os.Getenv("CG_API_KEY"); v != "" {
		c.appendKey(c.Provider, v)
	}
	// Overrides da poda determinística (Parte 3).
	if v := os.Getenv("CG_REDUCE_ENABLE"); v != "" {
		c.Reduce.Enabled = v == "1" || strings.EqualFold(v, "true")
	}
	if v := os.Getenv("CG_REDUCE_PERCENT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			c.Reduce.Percent = p
		}
	}
	if v := os.Getenv("CG_REDUCE_THRESHOLD"); v != "" {
		if t, err := strconv.Atoi(v); err == nil {
			c.Reduce.ThresholdTokens = t
		}
	}
	if v := os.Getenv("CG_REDUCE_KEEPRECENT"); v != "" {
		if k, err := strconv.Atoi(v); err == nil {
			c.Reduce.KeepRecent = k
		}
	}
	if v := os.Getenv("CG_REDUCE_MODE"); v != "" {
		c.Reduce.Mode = strings.ToLower(v)
	}
	if v := os.Getenv("CG_REDUCE_RECENCY"); v != "" {
		if r, err := strconv.ParseFloat(v, 64); err == nil {
			c.Reduce.Recency = r
		}
	}
	// CG_<PROVIDER>_API_KEY adiciona chave a um provedor específico.
	for _, kv := range os.Environ() {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			continue
		}
		name, value := parts[0], parts[1]
		if !strings.HasPrefix(name, "CG_") || !strings.HasSuffix(name, "_API_KEY") || name == "CG_API_KEY" {
			continue
		}
		provider := strings.ToLower(strings.TrimPrefix(strings.TrimSuffix(name, "_API_KEY"), "CG_"))
		c.appendKey(provider, value)
	}
}

func (c *Config) appendKey(provider, key string) {
	if c.Keys == nil {
		c.Keys = map[string][]string{}
	}
	c.Keys[provider] = append(c.Keys[provider], key)
}

// Validate confere o mínimo necessário para servir.
func (c *Config) Validate() error {
	if c.Provider == "" {
		return fmt.Errorf("config: provider é obrigatório")
	}
	if c.BaseURL == "" {
		return fmt.Errorf("config: base_url é obrigatório")
	}
	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	if err := c.checkSelfLoop(); err != nil {
		return err
	}
	if _, err := c.NonStreamTimeout(); err != nil {
		return err
	}
	if _, err := c.StreamTimeout(); err != nil {
		return err
	}
	c.normalizeReduce()
	return nil
}

// checkSelfLoop garante que base_url não aponte para o próprio listen —
// nesse caso o proxy se encaminharia a si mesmo em loop infinito.
func (c *Config) checkSelfLoop() error {
	raw := c.BaseURL
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("config: base_url %q inválido: %w", c.BaseURL, err)
	}
	if u.Host == "" {
		return fmt.Errorf("config: base_url %q não contém host/porto", c.BaseURL)
	}
	if strings.EqualFold(u.Host, c.Listen) {
		return fmt.Errorf("config: base_url (%s) aponta para o próprio listen (%s) — o proxy se encaminharia a si mesmo", c.BaseURL, c.Listen)
	}
	return nil
}

// normalizeReduce limita os parâmetros de redução a faixas seguras:
// percent em [0,95] (nunca zera o payload por completo), threshold >= 0,
// keep_recent >= 0 e mode em {trunc, smart} (vazio/inválido cai em smart).
// O default (reduce ausente) mantém enabled=false.
func (c *Config) normalizeReduce() {
	if c.Reduce.Percent < 0 {
		c.Reduce.Percent = 0
	}
	if c.Reduce.Percent > 95 {
		c.Reduce.Percent = 95
	}
	if c.Reduce.ThresholdTokens < 0 {
		c.Reduce.ThresholdTokens = 0
	}
	if c.Reduce.KeepRecent < 0 {
		c.Reduce.KeepRecent = 0
	}
	if math.IsNaN(c.Reduce.Recency) || c.Reduce.Recency < 0 {
		c.Reduce.Recency = 0
	}
	if c.Reduce.Recency > 0.95 {
		c.Reduce.Recency = 0.95
	}
	switch c.Reduce.Mode {
	case "trunc", "smart":
	default:
		c.Reduce.Mode = "smart"
	}
}

// NonStreamTimeout / StreamTimeout interpretam os tempos configurados.
func (c *Config) NonStreamTimeout() (time.Duration, error) {
	return parseTimeout(c.TimeoutNonStream, 30*time.Second)
}

func (c *Config) StreamTimeout() (time.Duration, error) {
	return parseTimeout(c.TimeoutStream, 10*time.Minute)
}

func parseTimeout(v string, def time.Duration) (time.Duration, error) {
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("config: timeout %q inválido: %w", v, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("config: timeout %q deve ser positivo", v)
	}
	return d, nil
}

// KeyFor devolve a chave do provedor (última configurada ganha).
func (c *Config) KeyFor(provider string) string {
	keys := c.Keys[provider]
	if len(keys) == 0 {
		return ""
	}
	return keys[len(keys)-1]
}

// NumKeys relata quantas chaves existem para o provedor (diagnóstico).
func (c *Config) NumKeys(provider string) int {
	return len(c.Keys[provider])
}

// ToYAML serializa a config para geração de exemplo (contextgraph init).
func (c *Config) ToYAML() []byte {
	out, _ := yaml.Marshal(c)
	return out
}
