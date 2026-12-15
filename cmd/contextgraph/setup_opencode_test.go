package main

import (
	"os"
	"testing"
)

// TestShouldAutoStart confere a detecção de "chamado via start --oc" pelo argv.
func TestShouldAutoStart(t *testing.T) {
	saved := os.Args
	defer func() { os.Args = saved }()

	os.Args = []string{"contextgraph", "start", "-oc"}
	if !shouldAutoStart() {
		t.Errorf("argv com 'start' deveria devolver true")
	}
	os.Args = []string{"contextgraph", "serve"}
	if shouldAutoStart() {
		t.Errorf("argv sem 'start' deveria devolver false")
	}
	os.Args = []string{"contextgraph"}
	if shouldAutoStart() {
		t.Errorf("argv vazio de subcomando deveria devolver false")
	}
}
