package agent

import (
	"errors"
	"fmt"
)

// ProviderFailure classifies a confirmed HTTP response without retaining its body.
type ProviderFailure struct {
	Status  int
	Message string
}

func (e *ProviderFailure) Error() string { return e.Message }

func HTTPFailure(status int, message string) error {
	return &ProviderFailure{Status: status, Message: message}
}

// Category exposes a stable operational class without provider response bodies.
func (e *ProviderFailure) Category() string {
	switch e.Status {
	case 400, 404, 422:
		return "request"
	case 401, 403:
		return "access"
	case 429:
		return "quota"
	case 502, 503, 504:
		return "temporary"
	default:
		return "provider"
	}
}

func retryable(err error) bool {
	var e *ProviderFailure
	return errors.As(err, &e) && e.Category() == "temporary"
}

func RetryMessage(attempt int) string {
	return fmt.Sprintf("Proveedor temporalmente indisponible · reintento %d/2", attempt)
}
