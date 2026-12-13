package http

import (
	"errors"
	"net"
	"net/http"
)

// translateStatus converte falhas upstream para o contrato público:
// timeout → 504; 4xx → 502 (o corpo já está traduzido pelo adapter);
// 5xx → 502.
func translateStatus(upstream int, err error) int {
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return http.StatusGatewayTimeout
	}
	return http.StatusBadGateway
}
