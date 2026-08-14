package ollamacloud

import (
	"errors"
	"fmt"
)

// ErrMissingAPIKey is returned by NewClient when no API key is provided via
// WithAPIKey and the OLLAMA_API_KEY environment variable is empty.
var ErrMissingAPIKey = errors.New("ollamacloud: missing API key (set OLLAMA_API_KEY or use WithAPIKey)")

// APIError is an error response from the Ollama Cloud API. When the response
// body is not the usual {"error": "..."} JSON shape, Message holds the raw
// body text instead.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("ollamacloud: API error (status %d): %s", e.StatusCode, e.Message)
}
