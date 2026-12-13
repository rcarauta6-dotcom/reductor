package http

import (
	"fmt"
	"net/http"
)

// WithRecoverer traduz pânico em 500 amigável (EC-04) e loga — sem
// vazar stack trace ao cliente.
func WithRecoverer(next http.Handler, logFunc func(msg string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				logFunc("pânico recuperado: " + fmt.Sprint(p))
				http.Error(w, "erro interno (EC-04); veja os logs", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
