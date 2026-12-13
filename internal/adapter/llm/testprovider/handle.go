package testprovider

import (
	"encoding/json"
	"io"
	"net/http"
)

type chatReq struct{ Stream bool `json:"stream"` }

func handle(w http.ResponseWriter, r *http.Request) {
	var req chatReq
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req)
	if !req.Stream {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(cannedJSON))
		return
	}
	writeSSE(w)
}
