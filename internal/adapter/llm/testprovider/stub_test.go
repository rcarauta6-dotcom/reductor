package testprovider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStubJSON(t *testing.T) {
	srv := New()
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"stream":false}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), `"stub"`) {
		t.Errorf("corpo = %s", body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestStubSSE(t *testing.T) {
	srv := New()
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if string(body) != sseEvents {
		t.Errorf("SSE = %q, quer %q", body, sseEvents)
	}
}

func TestHandleCorpoVazio(t *testing.T) {
	// sem stream no corpo -> JSON (caminho default do handle)
	srv := New()
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"id":"s"`) {
		t.Errorf("corpo = %s", body)
	}
}

func TestWriteSSEDireto(t *testing.T) {
	rec := httptest.NewRecorder()
	writeSSE(rec)
	if rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if rec.Body.String() != sseEvents {
		t.Errorf("corpo = %q", rec.Body.String())
	}
	if !rec.Flushed {
		t.Error("writeSSE deveria dar Flush")
	}
}
