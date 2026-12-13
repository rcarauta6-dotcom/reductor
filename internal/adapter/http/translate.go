package http

import (
	"errors"
	"net"
	"net/http"
)

// translateStatus converte falhas upstream para o contrato público:
// 5xx do provedor → 502; timeout → 504; demais → 502.
func translateStatus(upstream int, err error) int {
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return http.StatusGatewayTimeout
	}
	if upstream >= 400 && upstream < 500 {
		return http.StatusBadGateway
	}
	return http.StatusBadGateway
}
