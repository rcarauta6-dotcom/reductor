package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunInit confere o caminho feliz do `init`: escreve um config.yaml válido
// (YAML) no caminho informado por -o.
func TestRunInit(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "config.yaml")

	runInit([]string{"-o", out})

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("init deveria ter criado %s: %v", out, err)
	}
	s := string(data)
	if !strings.Contains(s, "provider:") || !strings.Contains(s, "listen:") {
		t.Errorf("config gerado não parece YAML de config do proxy:\n%s", s)
	}
}
