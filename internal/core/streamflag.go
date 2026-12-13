package core

import "encoding/json"

// StreamFlag indica se o corpo pede streaming ("stream": true).
func StreamFlag(raw []byte) bool {
	var m struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Stream
}
