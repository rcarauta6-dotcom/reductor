package testprovider

import (
	"net/http"
	"net/http/httptest"
)

// New sobe o stub OpenAI-compatível em /v1/chat/completions.
func New() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", handle)
	return httptest.NewServer(mux)
}
