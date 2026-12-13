package testprovider

import (
	"io"
	"net/http"
)

var sseEvents = "data: {\"id\":\"c1\"}\n\ndata: {\"id\":\"c2\"}\n"

func writeSSE(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	io.WriteString(w, sseEvents)
	w.(http.Flusher).Flush()
}
